import { describe, it, expect, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { ThemeProvider } from "@/platform/theme/ThemeContext";
import { ThemeToggle } from "./ThemeToggle";

describe("theme", () => {
  beforeEach(() => localStorage.clear());

  it("offers light, dark and system and applies the choice to the document", () => {
    render(
      <ThemeProvider>
        <ThemeToggle />
      </ThemeProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: /Вигляд/ }));
    fireEvent.click(screen.getByText("Темна тема"));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(localStorage.getItem("easyMourningReport.theme")).toBe("dark");
    fireEvent.click(screen.getByRole("button", { name: /Вигляд/ }));
    fireEvent.click(screen.getByText("Світла тема"));
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("remembers the stored choice and closes the menu on an outside click", () => {
    localStorage.setItem("easyMourningReport.theme", "dark");
    render(
      <ThemeProvider>
        <ThemeToggle />
        <p>outside</p>
      </ThemeProvider>,
    );
    expect(document.documentElement.dataset.theme).toBe("dark");
    const toggle = screen.getByRole("button", { name: /Вигляд/ });
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    fireEvent.mouseDown(screen.getByText("outside"));
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
  });

  it("scales the interface on this device and remembers it", () => {
    render(
      <ThemeProvider>
        <ThemeToggle />
      </ThemeProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: /Вигляд/ }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Зменшити інтерфейс" }));
    expect(document.documentElement.style.fontSize).toBe("90%");
    expect(localStorage.getItem("easyMourningReport.uiScale")).toBe("0.9");
    // The scale buttons keep the menu open.
    expect(screen.getByRole("menu")).toBeDefined();
    fireEvent.click(screen.getByRole("menuitem", { name: "Збільшити інтерфейс" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Збільшити інтерфейс" }));
    expect(document.documentElement.style.fontSize).toBe("110%");
    fireEvent.click(screen.getByRole("menuitem", { name: "Звичайний розмір" }));
    expect(document.documentElement.style.fontSize).toBe("");
    expect(localStorage.getItem("easyMourningReport.uiScale")).toBeNull();
  });

  it("is a keyboard menu: focus moves in, the chosen theme is announced, Escape returns to the trigger", () => {
    localStorage.setItem("easyMourningReport.theme", "dark");
    render(
      <ThemeProvider>
        <ThemeToggle />
      </ThemeProvider>,
    );
    const toggle = screen.getByRole("button", { name: /Вигляд/ });
    fireEvent.click(toggle);
    const dark = screen.getByRole("menuitemradio", { name: "Темна тема" });
    expect(dark.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("menuitemradio", { name: "Світла тема" }).getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("menuitemradio", { name: "Системна" }).getAttribute("aria-checked")).toBe("false");
    expect(document.activeElement).toBe(dark);
    fireEvent.keyDown(dark, { key: "ArrowDown" });
    expect(document.activeElement).toBe(screen.getByRole("menuitemradio", { name: "Системна" }));
    fireEvent.keyDown(document.activeElement!, { key: "Home" });
    expect(document.activeElement).toBe(screen.getByRole("menuitemradio", { name: "Світла тема" }));
    fireEvent.keyDown(document.activeElement!, { key: "ArrowUp" });
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "Збільшити інтерфейс" }));
    fireEvent.keyDown(document.activeElement!, { key: "Escape" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(toggle);
    fireEvent.keyDown(toggle, { key: "ArrowDown" });
    expect(document.activeElement).toBe(screen.getByRole("menuitemradio", { name: "Світла тема" }));
  });
});
