package app.feitin

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import java.io.File
import java.io.FileNotFoundException
import java.io.FileOutputStream
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.decodeFromStream
import kotlinx.serialization.json.encodeToStream

@Serializable
internal data class Session(val user: User, val sessionToken: String)

private fun AtomicFile.replace(write: (FileOutputStream) -> Unit) {
    val stream = startWrite()
    try {
        write(stream)
        finishWrite(stream)
    } catch (error: Exception) {
        failWrite(stream)
        throw error
    }
}

private fun cacheKey(value: String) = MessageDigest.getInstance("SHA-256")
    .digest(value.toByteArray()).joinToString("") { "%02x".format(it) }

@OptIn(ExperimentalSerializationApi::class)
internal class Storage(context: Context) {
    private val origin = BuildConfig.SERVER_URL
    private val directory = File(context.noBackupFilesDir, cacheKey(origin))
    private val login = AtomicFile(File(directory, "session"))
    private fun file(user: User) = AtomicFile(File(directory, cacheKey(user.id)))

    private fun key(): SecretKey {
        val alias = "feitin.session"
        val keys = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (keys.getKey(alias, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
            init(spec)
        }.generateKey()
    }

    fun remember(session: Session) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        cipher.updateAAD(origin.toByteArray())
        login.replace { stream ->
            stream.write(cipher.iv)
            stream.write(cipher.doFinal(codec.encodeToString(session).toByteArray()))
        }
    }

    fun restore(): Session? {
        val bytes = try { login.readFully() } catch (_: FileNotFoundException) { return null }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, bytes, 0, 12))
        cipher.updateAAD(origin.toByteArray())
        return codec.decodeFromString<Session>(cipher.doFinal(bytes, 12, bytes.size - 12).decodeToString())
    }

    fun forget(user: User, keepPending: Boolean) {
        login.delete()
        if (!keepPending) file(user).delete()
    }

    fun load(user: User): Snapshot = try {
        file(user).openRead().use { codec.decodeFromStream<Snapshot>(it) }
    } catch (_: FileNotFoundException) { Snapshot() }

    fun save(user: User, data: Snapshot) = file(user).replace { codec.encodeToStream(data, it) }
}
