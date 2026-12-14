import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { group, openGroupStyles } from "./styles-helpers";

// Spec: ADR-0042, milestone 10 of docs/specs/Block-styles.md: copy, paste and reset styles from the
// block options menu, and the list view's mark for styled blocks.
test("copy styles, paste them on another block, reset them, and see the mark in the list view", async ({
  page,
}) => {
  const inspector = await openGroupStyles(page);
  await inspector
    .getByRole("region", { name: "Border" })
    .getByRole("slider", { name: "Border width" })
    .fill("1");
  await expect(group(page).first()).toHaveClass(/rubrel-border-width-thin/);

  const options = page.getByRole("button", { name: "Options", exact: true });
  const item = (name: string) =>
    page.getByRole("menu", { name: "Options", exact: true }).getByRole("menuitem", { name, exact: true });
  await options.click();
  await item("Copy styles").click();
  await expect(page.getByRole("status").filter({ hasText: "Styles copied" })).toBeVisible();

  // A second group after the first one takes the styles.
  await options.click();
  await item("Add block after").click();
  await page.keyboard.type("/group");
  await page.keyboard.press("Enter");
  await expect(group(page)).toHaveCount(2);
  await expect(group(page).nth(1)).not.toHaveClass(/rubrel-border-width-thin/);
  // The list view selects the block itself, as a node, whatever the caret was in.
  await page.getByRole("button", { name: "Document overview", exact: true }).click();
  const tree = page.getByRole("tree");
  await tree.getByRole("treeitem", { level: 1 }).nth(1).click();
  await options.click();
  await item("Paste styles").click();
  await expect(group(page).nth(1)).toHaveClass(/rubrel-border-width-thin/);

  // The list view marks both, and the reset takes the mark away from the second one.
  await expect(tree.getByRole("treeitem", { name: /· Styled/ })).toHaveCount(2);
  const results = await new AxeBuilder({ page }).include('[role="tree"]').analyze();
  expect(results.violations.filter((v) => v.impact === "serious" || v.impact === "critical")).toEqual([]);

  await tree.getByRole("treeitem", { level: 1 }).nth(1).click();
  await options.click();
  await item("Reset styles").click();
  await expect(group(page).nth(1)).not.toHaveClass(/rubrel-border-width-thin/);
  await expect(group(page).first()).toHaveClass(/rubrel-border-width-thin/);
  await expect(tree.getByRole("treeitem", { name: /· Styled/ })).toHaveCount(1);
});
