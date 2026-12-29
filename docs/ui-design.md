# Feitin UI Design Specification

Approved visual direction for Feitin's Web and iOS PWA interface (Slice 4+).

## Visual Direction

**Classic Wunderlist ergonomics × Shades of Purple palette:**
- **Floating task cards** with subtle breathing room (`7px` gap, `10px` radius) over an atmospheric purple backdrop with gentle wave silhouettes — never flat borderless rows on plain white.
- **Header actions are icons at every width**, each with a tooltip and an accessible name. Header and section buttons are 26px high with 15px icons; on touch screens the header tap area is larger than the button. The header, sections and mobile bottom bar share one outline set, `web/src/components/Icon.tsx`; do not use emoji or text symbols there.
- **Translucent top header** and **fixed Quick Add bar** at the top of every list, showing live inline parsed tokens (`due date`, `recurrence`, `#Project`).
- **Three-column desktop layout:**
  1. Left **Sidebar** (`260px`): brand + live sync pill, smart views (`Hoje`, `Caixa de Entrada`, `Em breve`), `Compartilhados` lists, `Pessoais` lists, `+ Nova lista`, theme switcher, and admin invite button.
  2. Center **Canvas**: list header, Quick Add, `Atrasadas` (with one-click `Reagendar para hoje`), active sections/cards, and `Mostrar N concluídas` toggle pill.
  3. Right **Detail Drawer** (`330px`, collapsible): title edit, List, Section, Due date/time, Recurrence, quick reschedule buttons (`Amanhã`, `Sábado`, `+1 sem`), and Delete.
- **iOS PWA mobile layout (`<= 900px`):** full-bleed atmospheric canvas, bottom tab bar (`Hoje`, `Em breve`, `Listas`) respecting `env(safe-area-inset-bottom)`, slide-over sheet for task details and list picker.

## Themes (Per-Device Selectable)

Users can switch between **Lavanda (Dark)**, **Ametista (Light)**, or **Sistema** (persisted locally per device):

| Token | Lavanda (Dark — Default) | Ametista (Light) |
|---|---|---|
| Sidebar surface | `#181734` | `#f6f4fc` |
| Detail drawer surface | `#1d1b3d` | `#faf9fe` |
| Task card surface | `rgba(39, 36, 82, 0.92)` | `rgba(255, 255, 255, 0.96)` |
| Primary text | `#f7f6ff` | `#1e1d40` |
| Secondary / muted text | `#c9c5eb` / `#9c92d6` | `#433f73` / `#6e68a1` |
| Primary accent (purple) | `#b362ff` | `#6943ff` |
| Focus / active highlight (gold) | `#fad000` | `#d49b00` / `#fad000` |
| Today / synced (mint) | `#a5ff90` | `#168a53` |
| Overdue / destructive (coral) | `#ff628c` | `#d93664` |

## Interaction & Audio Details

- **Checkbox:** rounded square (`20px`, `6px` radius); clicking toggles completion immediately with optimistic local update.
- **Task context menu (desktop):** right-clicking a card opens complete, details, quick reschedule, `Mover para lista`, `Prioridade`, and delete. Completed tasks offer only reopen, details, and delete. Touch long-press stays reserved for dragging.
- **Completion "ding!":** subtle chime synthesized via Web Audio API (zero external audio files, 100% offline), enabled by default with a per-device mute toggle.
- **Language:** PT-BR primary UI copy, structured cleanly so EN localization can be added later.
