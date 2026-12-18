// The editor: the Monaco core, the Monarch grammars of all languages, and
// the editing features. It leaves out the language services of TypeScript,
// CSS, HTML, and JSON, which need their own workers and do not know the
// files of the repo. This module loads on the first use of the editor.
import * as monaco from "monaco-editor/editor/editor.api.js";
import EditorWorker from "monaco-editor/editor/editor.worker.js?worker";
import "monaco-editor/basic-languages/monaco.contribution.js";
import "monaco-editor/base/browser/ui/codicons/codicon/codicon.css";
import "monaco-editor/base/browser/ui/codicons/codicon/codicon-modifiers.css";
import "monaco-editor/editor/browser/coreCommands.js";
import "monaco-editor/editor/browser/widget/diffEditor/diffEditor.contribution.js";
import "monaco-editor/editor/common/standaloneStrings.js";
import "monaco-editor/editor/contrib/bracketMatching/browser/bracketMatching.js";
import "monaco-editor/editor/contrib/caretOperations/browser/caretOperations.js";
import "monaco-editor/editor/contrib/caretOperations/browser/transpose.js";
import "monaco-editor/editor/contrib/clipboard/browser/clipboard.js";
import "monaco-editor/editor/contrib/comment/browser/comment.js";
import "monaco-editor/editor/contrib/contextmenu/browser/contextmenu.js";
import "monaco-editor/editor/contrib/cursorUndo/browser/cursorUndo.js";
import "monaco-editor/editor/contrib/dnd/browser/dnd.js";
import "monaco-editor/features/find/register.js";
import "monaco-editor/editor/contrib/find/browser/findController.js";
import "monaco-editor/editor/contrib/folding/browser/folding.js";
import "monaco-editor/editor/contrib/fontZoom/browser/fontZoom.js";
import "monaco-editor/editor/contrib/hover/browser/hoverContribution.js";
import "monaco-editor/editor/contrib/gotoSymbol/browser/goToCommands.js";
import "monaco-editor/editor/contrib/gotoSymbol/browser/link/goToDefinitionAtPosition.js";
import "monaco-editor/editor/contrib/gotoError/browser/gotoError.js";
import "monaco-editor/editor/contrib/indentation/browser/indentation.js";
import "monaco-editor/editor/contrib/inPlaceReplace/browser/inPlaceReplace.js";
import "monaco-editor/editor/contrib/lineSelection/browser/lineSelection.js";
import "monaco-editor/editor/contrib/linesOperations/browser/linesOperations.js";
import "monaco-editor/editor/contrib/links/browser/links.js";
import "monaco-editor/editor/contrib/longLinesHelper/browser/longLinesHelper.js";
import "monaco-editor/editor/contrib/multicursor/browser/multicursor.js";
import "monaco-editor/editor/contrib/readOnlyMessage/browser/contribution.js";
import "monaco-editor/editor/contrib/smartSelect/browser/smartSelect.js";
import "monaco-editor/editor/contrib/stickyScroll/browser/stickyScrollContribution.js";
import "monaco-editor/editor/contrib/suggest/browser/suggestController.js";
import "monaco-editor/editor/contrib/tokenization/browser/tokenization.js";
import "monaco-editor/editor/contrib/unicodeHighlighter/browser/unicodeHighlighter.js";
import "monaco-editor/editor/contrib/unusualLineTerminators/browser/unusualLineTerminators.js";
import "monaco-editor/editor/contrib/wordHighlighter/browser/wordHighlighter.js";
import "monaco-editor/editor/contrib/wordOperations/browser/wordOperations.js";
import "monaco-editor/editor/contrib/wordPartOperations/browser/wordPartOperations.js";
import "monaco-editor/editor/standalone/browser/quickAccess/standaloneCommandsQuickAccess.js";
import "monaco-editor/editor/standalone/browser/quickAccess/standaloneGotoLineQuickAccess.js";
import "monaco-editor/editor/standalone/browser/quickAccess/standaloneHelpQuickAccess.js";

export { monaco };

// One worker for each label: it computes diffs, links, and word suggestions.
globalThis.MonacoEnvironment = { getWorker: () => new EditorWorker() };

function token(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

function hex(name: string): string {
  return token(name).replace(/^#/, "");
}

let themed = false;

/** Makes an editor in host, with the Noir colors of the page. */
export function create(host: HTMLElement): monaco.editor.IStandaloneCodeEditor {
  if (!themed) {
    monaco.editor.defineTheme("jad-noir", {
      base: "vs-dark",
      inherit: true,
      // Monaco wants token colors without the "#".
      rules: [
        { token: "keyword", foreground: hex("--attention") },
        { token: "number", foreground: hex("--attention") },
        { token: "string", foreground: hex("--sage") },
        { token: "comment", foreground: hex("--comment"), fontStyle: "italic" },
        { token: "constant", foreground: hex("--attention") },
        { token: "identifier", foreground: hex("--fg") },
        { token: "type", foreground: hex("--accent-soft") },
        { token: "function", foreground: hex("--accent-soft") },
        { token: "tag", foreground: hex("--accent-soft") },
        { token: "attribute.name", foreground: hex("--attention") },
        { token: "regexp", foreground: hex("--sage") },
        { token: "keyword.md", foreground: hex("--accent") },
      ],
      colors: {
        "editor.background": token("--bg"),
        "editor.foreground": token("--fg"),
        "editor.lineHighlightBackground": token("--active-line"),
        "editor.selectionBackground": token("--selection-strong"),
        "editorCursor.foreground": token("--attention"),
        "editorLineNumber.foreground": token("--line-number"),
        "editorWidget.background": token("--chrome"),
        "editorWidget.border": token("--border"),
        "scrollbarSlider.background": `${token("--scrollbar")}80`,
        // Monaco draws the vertical scrollbar over the text; an opaque
        // overview ruler under it keeps long lines from showing through.
        "editorOverviewRuler.background": token("--bg"),
        "editorOverviewRuler.border": token("--border"),
        "editorGutter.background": token("--bg"),
        "editor.lineHighlightBorder": token("--active-line"),
        "editorLineNumber.activeForeground": token("--fg-bright"),
        "editorIndentGuide.background1": token("--active-line"),
        "editorBracketMatch.border": token("--line-number"),
      },
    });
    themed = true;
  }
  const ed = monaco.editor.create(host, {
    theme: "jad-noir",
    model: null,
    automaticLayout: true,
    fontFamily: token("--font-code"),
    fontSize: Number.parseInt(token("--font-size-code"), 10) || 14,
    lineHeight: Number.parseInt(token("--line-height-code"), 10) || 21,
    minimap: { enabled: false },
    renderWhitespace: "selection",
    scrollBeyondLastLine: false,
    // Long lines wrap at the edge of the editor; Alt+Z turns it off and on.
    wordWrap: "on",
    wrappingIndent: "same",
  });
  ed.addAction({
    id: "jad.toggleWordWrap",
    label: "View: Toggle Word Wrap",
    keybindings: [monaco.KeyMod.Alt | monaco.KeyCode.KeyZ],
    run: (e) => {
      e.updateOptions({
        wordWrap: e.getOption(monaco.editor.EditorOption.wordWrap) === "off" ? "on" : "off",
      });
    },
  });
  return ed;
}

/** Makes the model of a file of a repo. Monaco picks the language from the extension. */
export function createModel(repo: string, path: string, text: string): monaco.editor.ITextModel {
  return monaco.editor.createModel(
    text,
    undefined,
    monaco.Uri.from({ scheme: "jad", authority: repo, path: `/${path}` }),
  );
}

/** Makes a read-only model with the text of a file in HEAD, for a diff. */
export function createHeadModel(
  repo: string,
  path: string,
  text: string,
): monaco.editor.ITextModel {
  return monaco.editor.createModel(
    text,
    undefined,
    monaco.Uri.from({ scheme: "jad-head", authority: repo, path: `/${path}` }),
  );
}

/** Makes a side-by-side diff editor in host. */
export function createDiff(host: HTMLElement): monaco.editor.IStandaloneDiffEditor {
  return monaco.editor.createDiffEditor(host, {
    theme: "jad-noir",
    automaticLayout: true,
    fontFamily: token("--font-code"),
    fontSize: Number.parseInt(token("--font-size-code"), 10) || 14,
    lineHeight: Number.parseInt(token("--line-height-code"), 10) || 21,
    minimap: { enabled: false },
    originalEditable: false,
    wordWrap: "on",
    wrappingIndent: "same",
    renderSideBySide: true,
    scrollBeyondLastLine: false,
  });
}
