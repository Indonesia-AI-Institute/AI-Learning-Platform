"use client";

// CKEditor 5 (GPL, D-009). Loaded only in the browser, through
// next/dynamic in TaskEditorForm: CKEditor needs the DOM.
import { useMemo } from "react";
import { CKEditor } from "@ckeditor/ckeditor5-react";
import {
  Autoformat, BlockQuote, Bold, ClassicEditor, Essentials, Heading, ImageBlock, ImageCaption,
  ImageTextAlternative, ImageToolbar, ImageUpload, Italic, Link, List, Paragraph, PasteFromOffice,
  Table, TableToolbar,
  type Editor, type EditorConfig,
} from "ckeditor5";
import "ckeditor5/ckeditor5.css";

export interface InstructionsEditorProps {
  /** The starting HTML; images already as blob: URLs. Read once. */
  initialHtml: string;
  onChange: (html: string) => void;
  /** Uploads an image and returns the URL the editor shows it by.
   *  Rejects with the message to show. */
  uploadImage: (file: File, editorHtml: string) => Promise<string>;
  onError: (message: string) => void;
  /** Where balloons (link, image toolbar) render: inside the modal, which
   *  keeps focus and pointer events to itself. */
  overlay?: HTMLElement;
  label: string;
  /** "literacy": a question's text, which may also hold block quotes and
   *  tables (D-019 point 6, service/literacy_question_html.go). */
  variant?: "task" | "literacy";
}

export default function InstructionsEditor({
  initialHtml, onChange, uploadImage, onError, overlay, label, variant = "task",
}: InstructionsEditorProps) {
  const question = variant === "literacy";
  // The config is read once, when the editor is created.
  const config = useMemo<EditorConfig>(() => {
    function UploadAdapter(editor: Editor) {
      editor.plugins.get("FileRepository").createUploadAdapter = (loader) => ({
        upload: async () => {
          const file = await loader.file;
          if (!file) throw "The image could not be read.";
          try {
            return { default: await uploadImage(file, editor.getData()) };
          } catch (e) {
            // A string is what CKEditor shows in its warning (caught below).
            throw e instanceof Error ? e.message : String(e);
          }
        },
        abort: () => {},
      });
      // Upload failures go under the editor, not to window.alert.
      editor.plugins.get("Notification").on(
        "show:warning",
        (evt, data: { message: unknown }) => {
          onError(typeof data.message === "string" ? data.message : "The image could not be uploaded.");
          evt.stop();
        },
        { priority: "high" },
      );
    }
    return {
      licenseKey: "GPL",
      label,
      // No AutoLink: its Enter handler deleted a just-inserted link's text
      // when Enter was pressed at the link's end (seen in the E2E run,
      // CKEditor 49.2). Links come from the toolbar button instead.
      plugins: [
        Essentials, Paragraph, Heading, Bold, Italic, List, Link, Autoformat, PasteFromOffice,
        ImageBlock, ImageCaption, ImageTextAlternative, ImageToolbar, ImageUpload,
        ...(question ? [BlockQuote, Table, TableToolbar] : []),
      ],
      extraPlugins: [UploadAdapter],
      // Only what the API's allowlist keeps (service/instructions.go).
      toolbar: question
        ? ["heading", "|", "bold", "italic", "|", "bulletedList", "numberedList", "|", "link", "blockQuote", "insertTable", "uploadImage", "|", "undo", "redo"]
        : ["heading", "|", "bold", "italic", "|", "bulletedList", "numberedList", "|", "link", "uploadImage", "|", "undo", "redo"],
      // No merge: the web app renders cells without colspan/rowspan.
      table: question ? { contentToolbar: ["tableColumn", "tableRow"] } : undefined,
      heading: {
        options: [
          { model: "paragraph", title: "Paragraph", class: "ck-heading_paragraph" },
          { model: "heading2", view: "h2", title: "Heading", class: "ck-heading_heading2" },
          { model: "heading3", view: "h3", title: "Subheading", class: "ck-heading_heading3" },
          { model: "heading4", view: "h4", title: "Minor heading", class: "ck-heading_heading4" },
        ],
      },
      image: {
        toolbar: ["toggleImageCaption", "imageTextAlternative"],
        // GIF is let through to uploadImage, which refuses it with the PRD's
        // message; a type left out here is dropped without a word.
        upload: { types: ["png", "jpeg", "webp", "gif"] },
      },
      link: { defaultProtocol: "https://", allowedProtocols: ["https?", "mailto"] },
      ui: overlay ? { overlayContainer: overlay } : undefined,
      initialData: initialHtml,
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div className="task-editor rounded-md text-sm">
      <CKEditor editor={ClassicEditor} config={config} onChange={(_, editor) => onChange(editor.getData())} />
    </div>
  );
}
