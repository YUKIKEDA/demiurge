// @relation(SPEC-017)
// @relation(SPEC-020)

export interface FocusTrapOptions {
  /** Callback invoked when Escape is pressed inside the trapped dialog. */
  onEscape?: () => void;
  /** Whether Tab / Shift+Tab should wrap strictly within the container (default: true). */
  trapTab?: boolean;
  /** Whether focus should be restored to the previously focused element on destroy (default: true). */
  restoreFocus?: boolean;
  /** Optional selector for the element to focus initially. */
  initialFocus?: string;
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
  '[contenteditable="true"]',
].join(', ');

/**
 * Returns focusable descendants in DOM order, excluding hidden elements.
 */
export function getFocusableElements(container: HTMLElement): HTMLElement[] {
  const candidates = Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR));
  return candidates.filter((el) => {
    if (el.hasAttribute('disabled') || el.getAttribute('aria-hidden') === 'true') return false;
    const style =
      typeof window !== 'undefined' && window.getComputedStyle ? window.getComputedStyle(el) : null;
    if (style && (style.display === 'none' || style.visibility === 'hidden')) return false;
    return true;
  });
}

/**
 * Computes which element should receive focus when Tab / Shift+Tab is pressed
 * inside a trapped container. Returns null when the browser's default Tab order
 * should proceed normally.
 */
export function computeNextTrapTarget(
  focusables: HTMLElement[],
  activeElement: Element | null,
  shiftKey: boolean,
): HTMLElement | null {
  if (focusables.length === 0) return null;
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  const idx = activeElement ? focusables.indexOf(activeElement as HTMLElement) : -1;

  if (shiftKey) {
    if (idx <= 0) return last;
    return null;
  }
  if (idx === -1 || idx === focusables.length - 1) return first;
  return null;
}

const activeTrapStack: HTMLElement[] = [];

/**
 * Returns true when `node` is the topmost active focus trap in the stack.
 */
export function isTopmostTrap(stack: readonly HTMLElement[], node: HTMLElement): boolean {
  return stack.length > 0 && stack[stack.length - 1] === node;
}

/**
 * Returns the current nesting depth of active focus traps (0-based before push, >=1 when active).
 */
export function getActiveTrapDepth(): number {
  return activeTrapStack.length;
}

/**
 * Svelte action that traps keyboard focus inside a modal/drawer, handles Escape,
 * sets initial focus on mount, and restores focus to the trigger element on destroy.
 */
export function focusTrap(node: HTMLElement, options: FocusTrapOptions = {}) {
  let opts = options;
  activeTrapStack.push(node);
  const previouslyFocused =
    typeof document !== 'undefined' && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;

  if (!node.hasAttribute('tabindex')) {
    node.setAttribute('tabindex', '-1');
  }

  const focusInitial = () => {
    if (opts.initialFocus) {
      const target = node.querySelector<HTMLElement>(opts.initialFocus);
      if (target) {
        target.focus();
        return;
      }
    }
    const focusables = getFocusableElements(node);
    if (focusables.length > 0) {
      focusables[0].focus();
    } else {
      node.focus();
    }
  };

  const rafId =
    typeof requestAnimationFrame === 'function'
      ? requestAnimationFrame(() => focusInitial())
      : window.setTimeout(() => focusInitial(), 0);

  const handleKeyDown = (e: KeyboardEvent) => {
    if (!isTopmostTrap(activeTrapStack, node)) return;
    if (e.key === 'Escape' && opts.onEscape) {
      if (node.querySelector('[role="combobox"][aria-expanded="true"]')) {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      opts.onEscape();
      return;
    }
    if (e.key !== 'Tab' || opts.trapTab === false) return;

    const focusables = getFocusableElements(node);
    if (focusables.length === 0) {
      e.preventDefault();
      node.focus();
      return;
    }
    const next = computeNextTrapTarget(focusables, document.activeElement, e.shiftKey);
    if (next) {
      e.preventDefault();
      next.focus();
    }
  };

  window.addEventListener('keydown', handleKeyDown, true);

  return {
    update(nextOptions: FocusTrapOptions = {}) {
      opts = nextOptions;
    },
    destroy() {
      if (typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(rafId);
      } else {
        clearTimeout(rafId);
      }
      const stackIdx = activeTrapStack.lastIndexOf(node);
      if (stackIdx >= 0) {
        activeTrapStack.splice(stackIdx, 1);
      }
      window.removeEventListener('keydown', handleKeyDown, true);
      if (opts.restoreFocus !== false && previouslyFocused && previouslyFocused.isConnected) {
        previouslyFocused.focus();
      }
    },
  };
}
