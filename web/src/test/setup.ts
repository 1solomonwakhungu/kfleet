import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';

// jsdom does not implement these browser APIs, which several @primer/react
// components (Dialog, UnderlineNav, ActionList) rely on for overflow handling.
if (!('ResizeObserver' in globalThis)) {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  globalThis.ResizeObserver = ResizeObserverStub as unknown as typeof ResizeObserver;
}

if (!('IntersectionObserver' in globalThis)) {
  class IntersectionObserverStub {
    readonly root = null;
    readonly rootMargin = '';
    readonly thresholds: readonly number[] = [];
    observe() {}
    unobserve() {}
    disconnect() {}
    takeRecords(): IntersectionObserverEntry[] {
      return [];
    }
  }
  globalThis.IntersectionObserver = IntersectionObserverStub as unknown as typeof IntersectionObserver;
}

if (typeof window.matchMedia !== 'function') {
  window.matchMedia = ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
}

// jsdom does not implement CSS.escape, which @primer/react's Tooltip uses via
// @oddbird/popover-polyfill when injecting popover styles.
if (typeof globalThis.CSS === 'undefined' || typeof globalThis.CSS.escape !== 'function') {
  const cssEscape = (value: string): string => {
    const str = String(value);
    let result = '';
    for (let i = 0; i < str.length; i++) {
      const codeUnit = str.charCodeAt(i);
      if (codeUnit === 0x0000) {
        result += '\uFFFD';
      } else if (
        (codeUnit >= 0x0001 && codeUnit <= 0x001f) ||
        codeUnit === 0x007f ||
        (i === 0 && codeUnit >= 0x0030 && codeUnit <= 0x0039) ||
        (i === 1 && codeUnit >= 0x0030 && codeUnit <= 0x0039 && str.charCodeAt(0) === 0x002d)
      ) {
        result += `\\${codeUnit.toString(16)} `;
      } else if (i === 0 && str.length === 1 && codeUnit === 0x002d) {
        result += `\\${str.charAt(i)}`;
      } else if (
        codeUnit >= 0x0080 ||
        codeUnit === 0x002d ||
        codeUnit === 0x005f ||
        (codeUnit >= 0x0030 && codeUnit <= 0x0039) ||
        (codeUnit >= 0x0041 && codeUnit <= 0x005a) ||
        (codeUnit >= 0x0061 && codeUnit <= 0x007a)
      ) {
        result += str.charAt(i);
      } else {
        result += `\\${str.charAt(i)}`;
      }
    }
    return result;
  };
  globalThis.CSS = {
    ...(globalThis.CSS ?? {}),
    escape: cssEscape,
  } as typeof CSS;
}

afterEach(() => {
  cleanup();
});
