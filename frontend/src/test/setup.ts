import { configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Under a busy machine (CI, several suites at once) a render can take longer than the 1 s default: wait up to 5 s
// for findBy*/waitFor before calling a test failed. A passing test still finishes as soon as its condition holds.
configure({ asyncUtilTimeout: 5000 });

// In-memory Storage mock
class LocalStorageMock implements Storage {
  private store: Record<string, string> = {};

  get length(): number {
    return Object.keys(this.store).length;
  }

  clear(): void {
    this.store = {};
  }

  getItem(key: string): string | null {
    return this.store[key] ?? null;
  }

  key(index: number): string | null {
    return Object.keys(this.store)[index] ?? null;
  }

  removeItem(key: string): void {
    delete this.store[key];
  }

  setItem(key: string, value: string): void {
    this.store[key] = String(value);
  }
}

const mockStorage = new LocalStorageMock();
Object.defineProperty(window, "localStorage", {
  value: mockStorage,
  writable: true,
});
Object.defineProperty(globalThis, "localStorage", {
  value: mockStorage,
  writable: true,
});

// Mock matchMedia for jsdom
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }),
});

// Each test starts with empty storage, so offline drafts and view preferences never leak between tests.
afterEach(() => {
  mockStorage.clear();
});
