/**
 * Global LIFO Escape-key stack for layered overlays (SelectMenu, ConfirmSheet,
 * CommandPalette, GlassSheet, Workspace Focus mode).
 *
 * Only the topmost active layer handles Escape; propagation is halted in the
 * capture phase so nested overlays (e.g. a SelectMenu or ConfirmSheet inside a
 * GlassSheet) never accidentally dismiss their parent sheet.
 */

type EscapeEntry = {
  id: number;
  handler: () => void;
};

let nextId = 1;
const stack: EscapeEntry[] = [];
let listenerAttached = false;

function handleKeyDown(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.isComposing || e.keyCode === 229 || stack.length === 0) return;
  const top = stack[stack.length - 1];
  e.preventDefault();
  e.stopPropagation();
  e.stopImmediatePropagation();
  top.handler();
}

function syncListener() {
  if (typeof window === 'undefined') return;
  if (stack.length > 0 && !listenerAttached) {
    window.addEventListener('keydown', handleKeyDown, true);
    listenerAttached = true;
  } else if (stack.length === 0 && listenerAttached) {
    window.removeEventListener('keydown', handleKeyDown, true);
    listenerAttached = false;
  }
}

export function pushEscapeHandler(handler: () => void): () => void {
  const id = nextId++;
  stack.push({ id, handler });
  syncListener();
  return () => {
    const idx = stack.findIndex((item) => item.id === id);
    if (idx !== -1) {
      stack.splice(idx, 1);
      syncListener();
    }
  };
}
