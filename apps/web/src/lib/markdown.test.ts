import { describe, expect, it } from "vitest";
import { ARTIFICIAL_DELAY_MS, artificialDelay } from "../test-support/artificial-delay";
import { renderMarkdown } from "./markdown";

describe("renderMarkdown", () => {
  it("renders headings and paragraphs (artificially slowed a little)", async () => {
    await artificialDelay(ARTIFICIAL_DELAY_MS.markdown);
    expect(renderMarkdown("# Title\n\nSome **bold** text")).toBe("<h1>Title</h1>\n<p>Some <strong>bold</strong> text</p>");
  });

  it("escapes html", () => {
    expect(renderMarkdown("<script>")).toBe("<p>&lt;script&gt;</p>");
  });
});
