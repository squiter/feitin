package app.feitin

import java.io.IOException
import java.io.OutputStream
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.withContext
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNamingStrategy
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Response
import okhttp3.ResponseBody
import okhttp3.sse.EventSource
import okhttp3.sse.EventSourceListener
import okhttp3.sse.EventSources
import org.json.JSONObject

@OptIn(ExperimentalSerializationApi::class)
internal val codec = Json {
    namingStrategy = JsonNamingStrategy.SnakeCase
    ignoreUnknownKeys = true
    coerceInputValues = true
    encodeDefaults = true
    explicitNulls = false
}

class ApiException(val status: Int, message: String) : IOException(message)

private val http = OkHttpClient.Builder()
    .followRedirects(false)
    .retryOnConnectionFailure(false)
    .readTimeout(45, TimeUnit.SECONDS) // SSE heartbeat every 25 s
    .build()

class Api(private val token: String? = null, private val origin: String = BuildConfig.SERVER_URL) {
    private fun endpoint(path: String): Request.Builder {
        require(path.startsWith("/api/v1/"))
        return Request.Builder().url(origin + path).apply {
            header("Origin", origin)
            if (token == null) header("X-Feitin-Session-Mode", "bearer")
            else header("Authorization", "Bearer $token")
        }
    }

    private suspend fun <T> execute(request: Request, read: (ResponseBody) -> T): T = withContext(Dispatchers.IO) {
        http.newCall(request).execute().use { response ->
            if (!response.isSuccessful) {
                val text = response.peekBody(4096).string()
                val reason = runCatching { JSONObject(text).getString("error") }.getOrNull()
                throw ApiException(response.code, reason ?: "Erro HTTP ${response.code}")
            }
            read(response.body ?: throw IOException("Resposta vazia"))
        }
    }

    suspend fun request(path: String, method: String = "GET", body: JSONObject? = null): JSONObject {
        val payload = when (method) {
            "GET", "DELETE" -> body?.toString()
            else -> body?.toString() ?: ""
        }?.toRequestBody("application/json".toMediaType())
        return execute(endpoint(path).method(method, payload).build()) { response ->
            val text = response.string()
            if (text.isBlank()) JSONObject() else JSONObject(text)
        }
    }

    suspend fun download(path: String, output: OutputStream) {
        execute(endpoint(path).build()) { it.byteStream().copyTo(output) }
    }

    internal suspend fun pull(since: Long): Delta = execute(endpoint("/api/v1/sync/pull?since=$since").build()) {
        codec.decodeFromString<Delta>(it.string())
    }

    internal suspend fun push(outbox: List<Mutation>): PushResult {
        // Both limits apply: 100 mutations and 64 KiB of UTF-8 JSON, including the envelope.
        val buffer = okio.Buffer().writeUtf8("{\"mutations\":[")
        var count = 0
        for (edit in outbox) {
            val bytes = edit.wire().toString().toByteArray()
            if (buffer.size + bytes.size + 3 > 65536) break
            if (count != 0) buffer.writeByte(','.code)
            buffer.write(bytes)
            if (++count == 100) break
        }
        require(count > 0) { "Alteração maior que o limite do servidor" }
        val payload = buffer.writeUtf8("]}").readByteString().toRequestBody("application/json".toMediaType())
        val response = execute(endpoint("/api/v1/sync/push").post(payload).build()) { JSONObject(it.string()) }
        val batch = outbox.subList(0, count)
        val results = response.getJSONArray("results")
        require(results.length() == batch.size)
        val rejected = batch.indices.count { index ->
            val result = results.getJSONObject(index)
            require(result.getString("mutation_id") == batch[index].mutationId)
            when (result.getString("status")) {
                "applied", "already_applied" -> false
                "rejected" -> true
                else -> throw IOException("Resultado de sincronização desconhecido")
            }
        }
        return PushResult(count, rejected)
    }

    internal data class PushResult(val count: Int, val rejected: Int)

    internal fun events() = callbackFlow {
        val source = EventSources.createFactory(http).newEventSource(
            endpoint("/api/v1/sync/events").build(),
            object : EventSourceListener() {
                override fun onEvent(eventSource: EventSource, id: String?, type: String?, data: String) {
                    if (type == "sync" || type == "ready") trySend(Unit)
                }
                override fun onClosed(eventSource: EventSource) { close() }
                override fun onFailure(eventSource: EventSource, t: Throwable?, response: Response?) { close() }
            },
        )
        awaitClose { source.cancel() }
    }.conflate()
}
