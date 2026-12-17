import { expect, test, type Locator, type Page } from "@playwright/test";
import { fakeAccess } from "./admin-access-api";
import { entryOf, fakeApi, SESSION } from "./admin-api";

// Spec: ADR-0047, ADR-0086: what the admin draws stays readable in both schemes (WCAG 2.2, 1.4.3 and
// 1.4.11), where axe is silent: admin parts on a theme's paper, selection marks and control edges.

type Part = "text" | "border" | "borderBottom" | "outline";

// The contrast of one colour of an element against what is painted behind it. Text is compared with the
// element's own background, a border or an outline with the background around the element.
const contrast = (target: Locator, part: Part) =>
  target.evaluate((node, part) => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 1;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    if (!context) throw new Error("no canvas");
    const paint = (colors: string[]) => {
      context.clearRect(0, 0, 1, 1);
      for (const color of colors) {
        context.fillStyle = color;
        context.fillRect(0, 0, 1, 1);
      }
      return [...context.getImageData(0, 0, 1, 1).data.slice(0, 3)];
    };
    const luminance = (rgb: number[]) =>
      rgb
        .map((value) => value / 255)
        .map((value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4))
        .reduce((sum, value, i) => sum + value * ([0.2126, 0.7152, 0.0722][i] ?? 0), 0);
    const behind = (from: Element | null) => {
      const colors: string[] = [];
      for (let n = from; n; n = n.parentElement) colors.unshift(getComputedStyle(n).backgroundColor);
      return ["#fff", ...colors];
    };
    const style = getComputedStyle(node);
    const under = behind(part === "text" ? node : node.parentElement);
    if (part === "outline" && style.outlineStyle === "none") return 1;
    const color = {
      text: style.color,
      border: style.borderTopColor,
      borderBottom: style.borderBottomColor,
      outline: style.outlineColor,
    }[part];
    const [high, low] = [luminance(paint([...under, color])), luminance(paint(under))].sort(
      (a, b) => b - a,
    ) as [number, number];
    return Math.round(((high + 0.05) / (low + 0.05)) * 100) / 100;
  }, part);

// A colour may still be fading in when the element appears: the contrast is waited for, not sampled once.
const atLeast = async (target: Locator, part: Part, minimum: number, what: string) => {
  await expect(target, what).toBeVisible();
  await expect.poll(() => contrast(target, part), { message: what }).toBeGreaterThanOrEqual(minimum);
};

async function themedEntry(page: Page) {
  await fakeApi(page, { entries: [entryOf("Hello")] });
  await page.route("**/api/v1/session", (route) => route.fulfill({ json: { ...SESSION, theme: "demo" } }));
  await page.route("**/entries/*/lock", (route) =>
    route.fulfill({
      json: { held: false, holder: { name: "Ada", you: true, since: "2026-12-14T12:00:00Z" }, beat: 600 },
    }),
  );
  await page.goto("/admin/#/collections/articles/e1");
  await expect(page.locator("style[data-rubrel-theme]")).toHaveCount(1);
}

for (const scheme of ["dark", "light"] as const) {
  test.describe(scheme, () => {
    test.use({ colorScheme: scheme, contextOptions: { reducedMotion: "reduce" } });

    test("what the admin draws on a theme's paper can be read", async ({ page }) => {
      await themedEntry(page);
      await atLeast(page.locator(".admin-title-input"), "text", 4.5, "entry title");
      await atLeast(page.locator(".admin-title-input"), "borderBottom", 3, "edge of the title field");
      await atLeast(page.getByText("Entry fields"), "text", 4.5, "fields disclosure");
      await atLeast(page.getByRole("button", { name: "Take over editing" }), "text", 4.5, "lock button");
      await atLeast(page.getByText(/open in another window/), "text", 4.5, "lock warning");
      await page.getByText("Entry fields").click();
      await atLeast(page.getByText(/Lowercase letters/), "text", 4.5, "field help");
      // A field on the paper is filled like one of the light theme, not with the Ink variant's grey.
      await expect(page.getByLabel("Slug")).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
      await page.getByRole("button", { name: "Editor options" }).click();
      await page.getByRole("menuitemradio", { name: "Markdown" }).click();
      await atLeast(page.locator(".rubrel-source > p"), "text", 4.5, "source view note");
    });

    test("the selected item of a menu and of the palette is marked", async ({ page }) => {
      await fakeApi(page, { entries: [entryOf("Hello")] });
      await page.goto("/admin/#/collections/articles");
      await page
        .getByRole("button", { name: /^Actions for/ })
        .first()
        .press("Enter");
      await atLeast(page.getByRole("menuitem").first(), "outline", 3, "menu item with the focus");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("menu")).toHaveCount(0);
      await page.getByRole("button", { name: /^Search/ }).click();
      await atLeast(page.locator('[role="option"][aria-selected="true"]'), "outline", 3, "palette option");
    });

    test("a permission that is not granted keeps the edge of its control", async ({ page }) => {
      await fakeApi(page);
      await fakeAccess(page);
      await page.goto("/admin/#/roles/editor");
      const refused = page.locator('.admin-wide-form td select:has(option[value=""]:checked)').first();
      await atLeast(refused, "border", 3, "role grid select set to No");
    });
  });
}

for (const scheme of ["dark", "light"] as const) {
  test.describe(`${scheme}, controls`, () => {
    test.use({ colorScheme: scheme, contextOptions: { reducedMotion: "reduce" } });

    test("the tick of a checked box reads against its fill", async ({ page }) => {
      await fakeApi(page, { entries: [entryOf("Hello")] });
      await page.goto("/admin/#/collections/articles");
      await page.getByRole("checkbox", { name: "Select Hello" }).click();
      await atLeast(
        page.getByRole("checkbox", { name: "Select Hello" }).locator("svg"),
        "text",
        4.5,
        "tick of the box",
      );
    });

    test("the size choices of the inspector have an edge", async ({ page }) => {
      await themedEntry(page);
      await page.getByText("First words").click();
      await atLeast(page.locator(".rubrel-segments").first(), "border", 3, "edge of a group of choices");
    });
  });
}
