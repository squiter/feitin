# Feitin for Raycast (Local Extension)

Quickly capture tasks into your self-hosted Feitin instance directly from Raycast on macOS.

## Commands

- **Quick Add Task** *(no-view / inline)* — capture a task directly from the Raycast launcher bar using Feitin's bilingual (PT-BR / EN) natural-language syntax (`hoje`, `amanhã`, `sexta`, `09:00`, `todo dia 10`, `p1`–`p4`, `@tags`, `#List`, `#List/Section`), plus an optional description argument.
- **Create Task** *(form)* — full form with live natural-language preview, description, list, section, due date/time, priority, deadline, recurrence, and `@labels`. Supports `⌘⇧↵` (**Create & Add Another**) for rapid capture.
- **Today's Tasks** *(list)* — view and complete today's and overdue tasks, or press `⌘N` to create a new task.

## Local Setup

1. Generate a Personal Access Token (`ftn_...`) in Feitin under **Configurações → Segurança → Tokens de API**.
2. Install dependencies and build the extension once:

```bash
cd raycast
npm install
npm run build
```

3. Import the local extension into Raycast:
   - Open Raycast and run **Import Extension**
   - Select the `raycast/` folder inside this repository
   - Or run `npm run dev` inside `raycast/` to register & hot-reload it in Raycast automatically
4. On first launch of any command, Raycast prompts for:
   - **Feitin Server URL** (e.g. `https://feitin.example.com`)
   - **API Token** (`ftn_...`)

Tip: bind a global hotkey (e.g. `⌥Space` or `⌘⇧N`) or alias (`ft`) to **Quick Add Task** or **Create Task** in Raycast → Extensions → Feitin.
