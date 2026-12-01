import { useEffect, useRef, useState, type ClipboardEvent, type DragEvent, type ReactNode } from "react";
import {
  X,
  Trash2,
  CheckCircle2,
  Circle,
  Pencil,
  Eye,
  Archive,
  ArchiveRestore,
  ImagePlus,
  CircleDot,
  SignalHigh,
  Users,
  Calendar,
  FolderKanban,
  Tag,
  Lock,
  Link2,
  type LucideIcon,
} from "lucide-react";
import Markdown from "react-markdown";
import { api, type Ticket, type TicketInput, type Project, type Team, type Subtask, type Question, type Comment, type TicketLink } from "../api/client";
import { STATUSES, STATUS_COLORS, statusLabel, priorityLabel } from "../lib/statuses";
import { t } from "../lib/i18n";
import { parseTags, tagNames } from "../lib/tags";
import { linkLabel } from "../lib/links";

// Preview of a description image: a click opens the picture full size in a new tab.
function DescriptionImage({ src, alt }: { src?: string | Blob; alt?: string }) {
  // The media folder may be cleaned by hand: a missing file shows a neutral placeholder, not a broken icon.
  const [missing, setMissing] = useState(false);
  if (typeof src !== "string") return null;
  if (missing) {
    return (
      <span className="inline-block rounded border border-dashed border-slate-600 px-2 py-1 text-xs italic text-slate-500">
        {t("ticket.imageMissing")}
      </span>
    );
  }
  return (
    <a href={src} target="_blank" rel="noreferrer" title={t("ticket.imageOpen")}>
      <img src={src} alt={alt} loading="lazy" onError={() => setMissing(true)} />
    </a>
  );
}

const PRIORITIES = ["urgent", "high", "medium", "low"];

// Стиль в духе Linear: тихие поля, которые подсвечиваются при наведении и фокусе.
const FIELD =
  "w-full rounded-md border border-transparent bg-slate-800/60 px-2 py-1 text-sm text-slate-200 placeholder:text-slate-600 hover:border-slate-700 focus:border-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500";
const PILL =
  "h-7 min-w-0 cursor-pointer rounded-md bg-slate-800/60 px-2 text-sm text-slate-200 hover:bg-slate-800 focus:outline-none focus:ring-1 focus:ring-blue-500";
const ICON_BUTTON =
  "flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-slate-500 transition-colors hover:bg-slate-800 hover:text-slate-200";
const ADD_BUTTON =
  "shrink-0 rounded-md bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-300 transition-colors hover:bg-slate-700";
const REMOVE_BUTTON = "text-slate-600 transition-all hover:text-red-400";

// Ширина панели: по умолчанию 960px (две колонки), хранится в localStorage.
const WIDTH_KEY = "taskboard.ticketPanelWidth";
const DEFAULT_WIDTH = 960;
const MIN_WIDTH = 640;

function clampWidth(w: number): number {
  const max = Math.max(MIN_WIDTH, window.innerWidth - 80);
  return Math.min(max, Math.max(MIN_WIDTH, Math.round(w)));
}

function readStoredWidth(): number {
  try {
    const raw = localStorage.getItem(WIDTH_KEY);
    if (raw !== null && Number.isFinite(Number(raw))) return clampWidth(Number(raw));
  } catch {
    // localStorage недоступен — используем значение по умолчанию
  }
  return clampWidth(DEFAULT_WIDTH);
}

function saveWidth(w: number) {
  try {
    localStorage.setItem(WIDTH_KEY, String(w));
  } catch {
    // localStorage недоступен — ширина просто не сохранится
  }
}

// Подзаголовок блока: тихий, со счётчиком справа.
function SectionTitle({
  title,
  count,
  warning,
}: {
  title: string;
  count?: number | string;
  warning?: string;
}) {
  return (
    <div className="mb-2 flex items-center gap-2 text-xs font-medium text-slate-500">
      <span>{title}</span>
      {warning && <span className="font-normal text-amber-400">{warning}</span>}
      {count !== undefined && <span className="font-normal tabular-nums text-slate-600">{count}</span>}
    </div>
  );
}

// Строка свойства: иконка и подпись слева, значение справа (как в Linear).
function PropRow({ icon: Icon, label, children }: { icon: LucideIcon; label: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 py-0.5">
      <span className="flex w-24 shrink-0 items-center gap-2 text-xs text-slate-500">
        <Icon className="h-3.5 w-3.5" />
        {label}
      </span>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

export default function TicketPanel({
  ticket,
  projects,
  teams,
  onClose,
  onUpdate,
  onDelete,
  onArchive,
}: {
  ticket: Ticket;
  projects: Project[];
  teams: Team[];
  onClose: () => void;
  onUpdate: (id: string, data: TicketInput) => void;
  onDelete: (id: string) => void;
  onArchive?: (id: string, archive: boolean) => Promise<void>;
}) {
  const [title, setTitle] = useState(ticket.title);
  const [description, setDescription] = useState(ticket.description);
  const [status, setStatus] = useState(ticket.status);
  const [priority, setPriority] = useState(ticket.priority);
  const [dueDate, setDueDate] = useState(ticket.dueDate || "");
  const [teamId, setTeamId] = useState(ticket.teamId || "");
  const [subtasks, setSubtasks] = useState<Subtask[]>(ticket.subtasks || []);
  const [newSubtask, setNewSubtask] = useState("");
  const [editingSubtask, setEditingSubtask] = useState<{ id: string; draft: string } | null>(null);
  const [subtaskError, setSubtaskError] = useState("");
  const subtaskCancel = useRef(false);
  const [questions, setQuestions] = useState<Question[]>(ticket.questions || []);
  const [answers, setAnswers] = useState<Record<string, string>>(
    Object.fromEntries((ticket.questions || []).map((q) => [q.id, q.answer])),
  );
  const [newQuestion, setNewQuestion] = useState("");
  const [comments, setComments] = useState<Comment[]>(ticket.comments || []);
  const [newComment, setNewComment] = useState("");
  const [postingComment, setPostingComment] = useState(false);
  const [commentError, setCommentError] = useState("");
  const [tags, setTags] = useState(tagNames(ticket).join(", "));
  const [newTag, setNewTag] = useState("");
  const [fields, setFields] = useState<Record<string, string>>(ticket.fields || {});
  const [newFieldName, setNewFieldName] = useState("");
  const [newFieldValue, setNewFieldValue] = useState("");
  const [blockedByKeys, setBlockedByKeys] = useState<string[]>(ticket.blockedByKeys || []);
  const [openBlockerKeys, setOpenBlockerKeys] = useState<string[]>(ticket.openBlockerKeys || []);
  const [newBlocker, setNewBlocker] = useState("");
  const [depError, setDepError] = useState("");
  const [links, setLinks] = useState<TicketLink[]>(ticket.links || []);
  const [newLinkTarget, setNewLinkTarget] = useState("");
  const [newLinkType, setNewLinkType] = useState("relates_to");
  const [linkError, setLinkError] = useState("");
  const [dirty, setDirty] = useState(false);
  const [descMode, setDescMode] = useState<"preview" | "write">(description ? "preview" : "write");

  // Ширина панели: перетаскивание левой ручки, значение сохраняется в localStorage.
  const [width, setWidth] = useState<number>(readStoredWidth);
  const widthRef = useRef(width);
  const dragRef = useRef(false);

  const markDirty = () => setDirty(true);

  // Включает режим редактирования описания и ставит курсор в поле (см. ref у textarea).
  const wantDescFocus = useRef(false);
  const enterDescWrite = () => {
    wantDescFocus.current = true;
    setDescMode("write");
  };

  // Image upload into the description: paste, drop or the button; the Markdown link goes to the cursor.
  const descRef = useRef<HTMLTextAreaElement>(null);
  const commentRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(0);
  const [imageError, setImageError] = useState("");

  // Uploads the images and puts their Markdown links into the text at the cursor, each on its own line.
  const insertImages = async (
    files: File[],
    el: HTMLTextAreaElement | null,
    apply: (update: (text: string) => string) => void,
    onInserted?: () => void,
  ) => {
    const images = files.filter((f) => f.type.startsWith("image/"));
    if (images.length === 0) return;
    let pos = el ? el.selectionEnd : 0;
    setImageError("");
    for (const file of images) {
      setUploading((n) => n + 1);
      try {
        const res = await api.tickets.uploadImage(ticket.id, file);
        const at = pos;
        apply((d) => {
          const p = Math.min(at, d.length);
          const before = d.slice(0, p);
          const after = d.slice(p);
          const pre = before && !before.endsWith("\n") ? "\n" : "";
          const post = after && !after.startsWith("\n") ? "\n" : "";
          return before + pre + res.markdown + post + after;
        });
        pos += (pos > 0 ? 1 : 0) + res.markdown.length;
        onInserted?.();
      } catch (e) {
        setImageError(t("ticket.imageError", { error: e instanceof Error ? e.message : String(e) }));
      } finally {
        setUploading((n) => n - 1);
      }
    }
  };

  const uploadImages = (files: File[]) => insertImages(files, descRef.current, setDescription, markDirty);
  const uploadCommentImages = (files: File[]) => insertImages(files, commentRef.current, setNewComment);

  const onDescPaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith("image/"));
    if (files.length === 0) return;
    e.preventDefault();
    void uploadImages(files);
  };

  const onDescDrop = (e: DragEvent<HTMLTextAreaElement>) => {
    const files = Array.from(e.dataTransfer.files).filter((f) => f.type.startsWith("image/"));
    if (files.length === 0) return;
    e.preventDefault();
    void uploadImages(files);
  };

  const tagList = parseTags(tags);
  const unansweredCount = questions.filter((q) => !q.answer.trim()).length;
  const subtasksDone = subtasks.filter((s) => s.completed).length;
  const projectName = projects.find((p) => p.id === ticket.projectId)?.name || "—";

  const labelFor = (name: string) => ticket.labels?.find((l) => l.name === name);

  const removeTag = (name: string) => {
    setTags(tagList.filter((x) => x !== name).join(", "));
    markDirty();
  };

  const addTag = () => {
    const tag = newTag.trim();
    if (tag && !tagList.includes(tag)) {
      setTags([...tagList, tag].join(", "));
      markDirty();
    }
    setNewTag("");
  };

  const handleTagKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addTag();
    } else if (e.key === "Backspace" && newTag === "" && tagList.length > 0) {
      removeTag(tagList[tagList.length - 1]);
    }
  };

  const onResizeStart = (e: React.PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    dragRef.current = true;
    e.currentTarget.setPointerCapture(e.pointerId);
  };

  const onResizeMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!dragRef.current) return;
    // Панель прижата к правому краю окна, поэтому ширина = расстояние от курсора до правого края.
    const next = clampWidth(window.innerWidth - e.clientX);
    widthRef.current = next;
    setWidth(next);
  };

  const onResizeEnd = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!dragRef.current) return;
    dragRef.current = false;
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId);
    }
    saveWidth(widthRef.current);
  };

  const onResizeReset = () => {
    const next = clampWidth(DEFAULT_WIDTH);
    widthRef.current = next;
    setWidth(next);
    saveWidth(next);
  };

  const handleSave = () => {
    onUpdate(ticket.id, {
      title,
      description,
      status,
      priority,
      dueDate: dueDate || undefined,
      teamId: teamId || undefined,
      labels: parseTags(tags),
    });
    setDirty(false);
  };

  // Autosave: 800 ms after the last change the ticket is saved (any further change restarts the wait)
  useEffect(() => {
    if (!dirty) return;
    const timer = window.setTimeout(() => {
      onUpdate(ticket.id, {
        title,
        description,
        status,
        priority,
        dueDate: dueDate || undefined,
        teamId: teamId || undefined,
        labels: parseTags(tags),
      });
      setDirty(false);
    }, 800);
    return () => window.clearTimeout(timer);
  }, [dirty, title, description, status, priority, dueDate, teamId, tags, ticket.id, onUpdate]);

  // Closing the panel saves pending changes first, so nothing is lost
  const closeWithSave = () => {
    if (dirty) handleSave();
    onClose();
  };

  const applyFields = (tk: Ticket) => setFields(tk.fields || {});

  const applyDependencies = (tk: Ticket) => {
    setBlockedByKeys(tk.blockedByKeys || []);
    setOpenBlockerKeys(tk.openBlockerKeys || []);
  };

  // Пустое значение удаляет поле.
  const handleSaveField = async (name: string, value: string) => {
    if ((ticket.fields?.[name] ?? "") === value.trim() && value) return;
    applyFields(await api.tickets.setFields(ticket.id, { [name]: value }));
  };

  const handleAddField = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newFieldName.trim() || !newFieldValue.trim()) return;
    applyFields(await api.tickets.setFields(ticket.id, { [newFieldName]: newFieldValue }));
    setNewFieldName("");
    setNewFieldValue("");
  };

  const handleAddDependency = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newBlocker.trim()) return;
    try {
      applyDependencies(await api.tickets.addDependency(ticket.id, newBlocker.trim()));
      setNewBlocker("");
      setDepError("");
    } catch (err) {
      setDepError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleRemoveDependency = async (key: string) => {
    applyDependencies(await api.tickets.removeDependency(ticket.id, key));
  };

  const handleAddLink = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newLinkTarget.trim()) return;
    try {
      // The ticket in this panel is the source of the new link, so the response is this ticket.
      const updated = await api.tickets.addLink(ticket.id, newLinkTarget.trim(), newLinkType);
      setLinks(updated.links || []);
      setNewLinkTarget("");
      setLinkError("");
    } catch (err) {
      setLinkError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleRemoveLink = async (link: TicketLink) => {
    // The link is stored from its source ticket: for "in" the other ticket is the source.
    const [from, to] = link.direction === "in" ? [link.key, ticket.id] : [ticket.id, link.key];
    try {
      await api.tickets.removeLink(from, to, link.type);
      setLinks((prev) => prev.filter((l) => l !== link));
      setLinkError("");
    } catch (err) {
      setLinkError(err instanceof Error ? err.message : String(err));
    }
  };

  // Подзадача сохраняется при потере фокуса или по Enter; пустое поле ничего не делает.
  const saveNewSubtask = async () => {
    const title = newSubtask.trim();
    if (!title) return;
    setNewSubtask("");
    const sub = await api.tickets.addSubtask(ticket.id, title);
    setSubtasks((prev) => [...prev, sub]);
  };

  // Сохраняет новое название подзадачи при потере фокуса; Escape отменяет (subtaskCancel).
  const finishSubtaskEdit = async (sub: Subtask, value: string) => {
    setEditingSubtask(null);
    if (subtaskCancel.current) {
      subtaskCancel.current = false;
      return;
    }
    const title = value.trim();
    if (!title || title === sub.title) return;
    try {
      const updated = await api.subtasks.update(sub.id, title);
      setSubtasks((prev) => prev.map((s) => (s.id === sub.id ? updated : s)));
      setSubtaskError("");
    } catch (e) {
      setSubtaskError(t("ticket.subtaskError", { error: e instanceof Error ? e.message : String(e) }));
    }
  };

  const handleToggleSubtask = async (id: string) => {
    const updated = await api.subtasks.toggle(id);
    setSubtasks((prev) => prev.map((s) => (s.id === id ? updated : s)));
  };

  const handleDeleteSubtask = async (id: string) => {
    await api.subtasks.delete(id);
    setSubtasks((prev) => prev.filter((s) => s.id !== id));
  };

  // Saves on blur like custom fields; skipped when the answer did not change.
  const handleSaveAnswer = async (id: string) => {
    const value = answers[id] ?? "";
    const current = questions.find((q) => q.id === id);
    if (!current || current.answer === value) return;
    const updated = await api.questions.answer(id, value);
    setQuestions((prev) => prev.map((q) => (q.id === id ? updated : q)));
  };

  const handleAddQuestion = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newQuestion.trim()) return;
    const q = await api.tickets.addQuestion(ticket.id, newQuestion);
    setQuestions((prev) => [...prev, q]);
    setAnswers((prev) => ({ ...prev, [q.id]: q.answer }));
    setNewQuestion("");
  };

  const handleAddComment = async () => {
    const body = newComment.trim();
    if (!body || postingComment) return;
    setPostingComment(true);
    setCommentError("");
    try {
      const c = await api.tickets.addComment(ticket.id, body);
      setComments((prev) => [...prev, c]);
      setNewComment("");
    } catch (e) {
      setCommentError(t("ticket.commentError", { error: e instanceof Error ? e.message : String(e) }));
    } finally {
      setPostingComment(false);
    }
  };

  const handleDeleteQuestion = async (id: string) => {
    await api.questions.delete(id);
    setQuestions((prev) => prev.filter((q) => q.id !== id));
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-black/40" onClick={closeWithSave} />
      <div
        className="relative flex h-full flex-col border-l border-slate-800 bg-slate-900"
        style={{ width, maxWidth: "100vw" }}
      >
        {/* Ручка изменения ширины: перетаскивание, двойной клик — сброс на стандартную ширину. */}
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label={t("ticket.resizeLabel")}
          title={t("ticket.resizeHint")}
          onPointerDown={onResizeStart}
          onPointerMove={onResizeMove}
          onPointerUp={onResizeEnd}
          onPointerCancel={onResizeEnd}
          onDoubleClick={onResizeReset}
          className="absolute inset-y-0 left-0 z-20 w-1.5 -translate-x-1/2 cursor-col-resize touch-none hover:bg-blue-500/50"
        />

        {/* Верхняя строка: хлебные крошки слева, действия справа */}
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-slate-800 px-4">
          <div className="flex min-w-0 items-center gap-2 text-sm text-slate-500">
            <span className="truncate">{projectName}</span>
            <span className="text-slate-700">/</span>
            <span className="font-mono text-slate-300">
              {ticket.projectPrefix}-{ticket.number}
            </span>
            {links
              .filter((l) => l.type === "duplicates" && l.direction === "out")
              .map((l) => (
                <span
                  key={l.key}
                  className="inline-flex items-center rounded bg-orange-500/10 px-1.5 py-0.5 text-[11px] font-medium text-orange-400"
                >
                  {t("ticket.duplicateOf", { key: l.key })}
                </span>
              ))}
          </div>
          <div className="ml-auto flex items-center gap-1">
            {dirty && <span className="mr-2 text-xs text-slate-500">{t("ticket.autosaving")}</span>}
            {onArchive && (
              <button
                onClick={() => {
                  if (dirty) handleSave();
                  onArchive(ticket.id, !ticket.archivedAt);
                  onClose();
                }}
                title={ticket.archivedAt ? t("ticket.unarchive") : t("ticket.archiveHint")}
                aria-label={ticket.archivedAt ? t("ticket.unarchive") : t("ticket.archive")}
                className={ICON_BUTTON}
              >
                {ticket.archivedAt ? <ArchiveRestore className="h-4 w-4" /> : <Archive className="h-4 w-4" />}
              </button>
            )}
            <button
              onClick={() => {
                setDirty(false);
                onDelete(ticket.id);
                onClose();
              }}
              className={`${ICON_BUTTON} hover:text-red-400`}
            >
              <Trash2 className="h-4 w-4" />
            </button>
            <button onClick={closeWithSave} className={ICON_BUTTON} aria-label={t("common.close")}>
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="flex min-h-0 flex-1">
          {/* Основная колонка: заголовок, описание, подзадачи, вопросы */}
          <div className="min-w-0 flex-1 space-y-8 overflow-y-auto px-8 py-6">
            <input
              value={title}
              onChange={(e) => {
                setTitle(e.target.value);
                markDirty();
              }}
              className="w-full bg-transparent text-2xl font-semibold leading-tight text-slate-100 placeholder:text-slate-600 focus:outline-none"
            />

            <section>
              {/* Нажатие на кнопки не уводит фокус из поля описания: иначе режим переключится раньше времени */}
              <div className="mb-2 flex items-center gap-1" onMouseDown={(e) => e.preventDefault()}>
                <button
                  type="button"
                  onClick={enterDescWrite}
                  className={`inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs transition-colors ${
                    descMode === "write" ? "bg-slate-800 text-slate-100" : "text-slate-500 hover:text-slate-300"
                  }`}
                >
                  <Pencil className="h-3 w-3" />
                  {t("ticket.descWrite")}
                </button>
                <button
                  type="button"
                  onClick={() => setDescMode("preview")}
                  className={`inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs transition-colors ${
                    descMode === "preview" ? "bg-slate-800 text-slate-100" : "text-slate-500 hover:text-slate-300"
                  }`}
                >
                  <Eye className="h-3 w-3" />
                  {t("ticket.descPreview")}
                </button>
                <button
                  type="button"
                  title={t("ticket.imageHint")}
                  onClick={() => {
                    setDescMode("write");
                    fileInputRef.current?.click();
                  }}
                  className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs text-slate-500 transition-colors hover:text-slate-300"
                >
                  <ImagePlus className="h-3 w-3" />
                  {t("ticket.imageButton")}
                </button>
                <input
                  ref={fileInputRef}
                  type="file"
                  accept="image/png,image/jpeg,image/gif,image/webp"
                  multiple
                  className="hidden"
                  onChange={(e) => {
                    void uploadImages(Array.from(e.target.files ?? []));
                    e.target.value = "";
                  }}
                />
                {uploading > 0 && <span className="ml-2 text-xs text-blue-400">{t("ticket.imageUploading")}</span>}
              </div>
              {descMode === "write" ? (
                <textarea
                  ref={(el) => {
                    descRef.current = el;
                    if (el && wantDescFocus.current) {
                      wantDescFocus.current = false;
                      el.focus();
                      el.setSelectionRange(el.value.length, el.value.length);
                    }
                  }}
                  onBlur={() => {
                    // Потеря фокуса из-за открытия окна выбора файла не выходит из режима редактирования
                    if (!document.hasFocus()) return;
                    setDescMode("preview");
                  }}
                  onPaste={onDescPaste}
                  onDrop={onDescDrop}
                  value={description}
                  onChange={(e) => {
                    setDescription(e.target.value);
                    markDirty();
                  }}
                  rows={8}
                  placeholder={t("ticket.descPlaceholder")}
                  className="min-h-[10rem] w-full resize-y rounded-lg border border-slate-800 bg-slate-950/40 p-3 font-mono text-sm text-slate-300 placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500"
                />
              ) : description ? (
                <div
                  onClick={(e) => {
                    // Клик по ссылке или картинке открывает их, а не режим редактирования
                    if ((e.target as HTMLElement).closest("a")) return;
                    enterDescWrite();
                  }}
                  className="prose-card min-h-[10rem] cursor-text overflow-y-auto rounded-lg border border-slate-800 bg-slate-950/40 p-3"
                >
                  <Markdown components={{ img: DescriptionImage }}>{description}</Markdown>
                </div>
              ) : (
                <div
                  onClick={enterDescWrite}
                  className="min-h-[10rem] cursor-text rounded-lg border border-slate-800 bg-slate-950/40 p-3 text-sm text-slate-600"
                >
                  {t("ticket.descEmpty")}
                </div>
              )}
              {imageError && <p className="mt-1 text-xs text-red-400">{imageError}</p>}
            </section>

            <section>
              <SectionTitle
                title={t("ticket.section.subtasks")}
                count={subtasks.length > 0 ? `${subtasksDone}/${subtasks.length}` : undefined}
              />
              {subtasks.length > 0 && (
                <div className="mb-2 h-1 overflow-hidden rounded-full bg-slate-800">
                  <div
                    className="h-full rounded-full bg-blue-500 transition-all"
                    style={{ width: `${Math.round((subtasksDone / subtasks.length) * 100)}%` }}
                  />
                </div>
              )}
              <div className="space-y-0.5">
                {subtasks.map((sub) => (
                  <div
                    key={sub.id}
                    className="group flex items-center gap-2.5 rounded-md px-1.5 py-1 hover:bg-slate-800/50"
                  >
                    <button onClick={() => handleToggleSubtask(sub.id)} className="shrink-0">
                      {sub.completed ? (
                        <CheckCircle2 className="h-4 w-4 text-green-500" />
                      ) : (
                        <Circle className="h-4 w-4 text-slate-600" />
                      )}
                    </button>
                    {editingSubtask?.id === sub.id ? (
                      <input
                        autoFocus
                        value={editingSubtask.draft}
                        onChange={(e) => setEditingSubtask({ id: sub.id, draft: e.target.value })}
                        onBlur={(e) => void finishSubtaskEdit(sub, e.currentTarget.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.currentTarget.blur();
                          } else if (e.key === "Escape") {
                            subtaskCancel.current = true;
                            e.currentTarget.blur();
                          }
                        }}
                        className={`${FIELD} flex-1 py-0.5 text-sm`}
                      />
                    ) : (
                      <span
                        role="button"
                        tabIndex={0}
                        onClick={() => setEditingSubtask({ id: sub.id, draft: sub.title })}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") setEditingSubtask({ id: sub.id, draft: sub.title });
                        }}
                        className={`flex-1 cursor-text text-sm ${sub.completed ? "text-slate-600 line-through" : "text-slate-300"}`}
                      >
                        {sub.title}
                      </span>
                    )}
                    <button
                      onClick={() => handleDeleteSubtask(sub.id)}
                      className={`opacity-0 group-hover:opacity-100 ${REMOVE_BUTTON}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
              <div className="mt-1 flex items-center gap-2.5 px-1.5 py-1">
                <Circle className="h-4 w-4 shrink-0 text-slate-700" />
                <input
                  value={newSubtask}
                  onChange={(e) => setNewSubtask(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      void saveNewSubtask();
                    } else if (e.key === "Escape") {
                      setNewSubtask("");
                    }
                  }}
                  onBlur={() => void saveNewSubtask()}
                  placeholder={t("ticket.addSubtaskPlaceholder")}
                  className={FIELD}
                />
              </div>
              {subtaskError && <p className="mt-1 px-1.5 text-xs text-red-400">{subtaskError}</p>}
            </section>

            <section>
              <SectionTitle
                title={t("ticket.section.questions")}
                count={questions.length}
                warning={unansweredCount > 0 ? t("ticket.unanswered", { count: unansweredCount }) : undefined}
              />
              <div className="space-y-2">
                {questions.map((q) => {
                  const unanswered = !q.answer.trim();
                  return (
                    <div
                      key={q.id}
                      className={`group rounded-lg border px-3 py-2 ${
                        unanswered ? "border-amber-500/50 bg-amber-500/5" : "border-slate-800 bg-slate-950/40"
                      }`}
                    >
                      <div className="flex items-start gap-2">
                        <p className="flex-1 whitespace-pre-wrap text-sm text-slate-200">{q.text}</p>
                        <button
                          onClick={() => handleDeleteQuestion(q.id)}
                          className={`opacity-0 group-hover:opacity-100 ${REMOVE_BUTTON}`}
                        >
                          <X className="h-3.5 w-3.5" />
                        </button>
                      </div>
                      <textarea
                        value={answers[q.id] ?? ""}
                        onChange={(e) => setAnswers((prev) => ({ ...prev, [q.id]: e.target.value }))}
                        onBlur={() => handleSaveAnswer(q.id)}
                        rows={2}
                        placeholder={t("ticket.answerPlaceholder")}
                        className={`${FIELD} mt-1.5 resize-y`}
                      />
                    </div>
                  );
                })}
              </div>
              <form onSubmit={handleAddQuestion} className="mt-2 flex gap-2">
                <input
                  value={newQuestion}
                  onChange={(e) => setNewQuestion(e.target.value)}
                  placeholder={t("ticket.addQuestionPlaceholder")}
                  className={FIELD}
                />
                <button type="submit" className={ADD_BUTTON}>
                  {t("common.add")}
                </button>
              </form>
            </section>

            <section>
              <SectionTitle title={t("ticket.section.comments")} count={comments.length || undefined} />
              <div className="space-y-2">
                {comments.map((c) => (
                  <div key={c.id} className="rounded-lg border border-slate-800 bg-slate-950/40 px-3 py-2">
                    <div className="mb-1 flex items-baseline gap-2 text-xs">
                      <span className="font-medium text-slate-300">{c.author}</span>
                      <span className="text-slate-600">{new Date(c.createdAt).toLocaleString()}</span>
                    </div>
                    <div className="prose-card text-sm">
                      <Markdown components={{ img: DescriptionImage }}>{c.body}</Markdown>
                    </div>
                  </div>
                ))}
              </div>
              <div className="mt-2 space-y-2">
                <textarea
                  ref={commentRef}
                  value={newComment}
                  onChange={(e) => setNewComment(e.target.value)}
                  onPaste={(e) => {
                    const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith("image/"));
                    if (files.length === 0) return;
                    e.preventDefault();
                    void uploadCommentImages(files);
                  }}
                  onDrop={(e) => {
                    const files = Array.from(e.dataTransfer.files).filter((f) => f.type.startsWith("image/"));
                    if (files.length === 0) return;
                    e.preventDefault();
                    void uploadCommentImages(files);
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                      e.preventDefault();
                      void handleAddComment();
                    }
                  }}
                  rows={3}
                  placeholder={t("ticket.commentPlaceholder")}
                  className={`${FIELD} resize-y`}
                />
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate text-xs text-red-400">{commentError || imageError}</span>
                  {uploading > 0 && <span className="text-xs text-blue-400">{t("ticket.imageUploading")}</span>}
                  <button
                    type="button"
                    onClick={() => void handleAddComment()}
                    disabled={postingComment || !newComment.trim()}
                    className={`${ADD_BUTTON} disabled:opacity-40`}
                  >
                    {t("ticket.commentSend")}
                  </button>
                </div>
              </div>
            </section>
          </div>

          {/* Колонка свойств */}
          <aside className="w-72 shrink-0 space-y-6 overflow-y-auto border-l border-slate-800 bg-slate-950/30 px-4 py-6">
            <div className="space-y-0.5">
              <PropRow icon={CircleDot} label={t("ticket.status")}>
                <span className="inline-flex items-center gap-2">
                  <span className={`h-2 w-2 shrink-0 rounded-full ${STATUS_COLORS[status] ?? "bg-slate-500"}`} />
                  <select
                    value={status}
                    onChange={(e) => {
                      setStatus(e.target.value);
                      markDirty();
                    }}
                    className={PILL}
                  >
                    {STATUSES.map((s) => (
                      <option key={s} value={s}>
                        {statusLabel(s)}
                      </option>
                    ))}
                  </select>
                </span>
              </PropRow>
              <PropRow icon={SignalHigh} label={t("ticket.priority")}>
                <select
                  value={priority}
                  onChange={(e) => {
                    setPriority(e.target.value);
                    markDirty();
                  }}
                  className={PILL}
                >
                  {PRIORITIES.map((p) => (
                    <option key={p} value={p}>
                      {priorityLabel(p)}
                    </option>
                  ))}
                </select>
              </PropRow>
              <PropRow icon={Users} label={t("ticket.team")}>
                <select
                  value={teamId}
                  onChange={(e) => {
                    setTeamId(e.target.value);
                    markDirty();
                  }}
                  className={PILL}
                >
                  <option value="">{t("common.none")}</option>
                  {teams.map((tm) => (
                    <option key={tm.id} value={tm.id}>
                      {tm.name}
                    </option>
                  ))}
                </select>
              </PropRow>
              <PropRow icon={Calendar} label={t("ticket.dueDate")}>
                <input
                  type="date"
                  value={dueDate}
                  onChange={(e) => {
                    setDueDate(e.target.value);
                    markDirty();
                  }}
                  className={PILL}
                />
              </PropRow>
              <PropRow icon={FolderKanban} label={t("ticket.project")}>
                <span className="block truncate px-2 text-sm text-slate-300">{projectName}</span>
              </PropRow>
            </div>

            <div>
              <SectionTitle title={t("ticket.section.tags")} count={tagList.length} />
              <div className="mb-2 flex flex-wrap gap-1">
                {tagList.map((name) => {
                  const label = labelFor(name);
                  return (
                    <span
                      key={name}
                      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs ${
                        label?.color ? "" : "bg-blue-500/15 text-blue-300"
                      }`}
                      style={label?.color ? { backgroundColor: label.color + "1a", color: label.color } : undefined}
                    >
                      <Tag className="h-3 w-3 opacity-70" />
                      {name}
                      <button
                        type="button"
                        onClick={() => removeTag(name)}
                        aria-label={t("ticket.removeTag", { name })}
                        className="opacity-70 transition-opacity hover:opacity-100"
                      >
                        <X className="h-3 w-3" />
                      </button>
                    </span>
                  );
                })}
              </div>
              <input
                value={newTag}
                onChange={(e) => setNewTag(e.target.value)}
                onKeyDown={handleTagKeyDown}
                placeholder={t("ticket.addTagPlaceholder")}
                className={FIELD}
              />
            </div>

            <div>
              <SectionTitle title={t("ticket.section.fields")} />
              <div className="space-y-1">
                {Object.keys(fields)
                  .sort()
                  .map((name) => (
                    <div key={name} className="group flex items-center gap-2">
                      <span className="w-20 shrink-0 truncate text-xs text-slate-500" title={name}>
                        {name}
                      </span>
                      <input
                        value={fields[name]}
                        onChange={(e) => setFields((prev) => ({ ...prev, [name]: e.target.value }))}
                        onBlur={() => handleSaveField(name, fields[name])}
                        className={FIELD}
                      />
                      <button onClick={() => handleSaveField(name, "")} className={REMOVE_BUTTON}>
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
              </div>
              <form onSubmit={handleAddField} className="mt-2 space-y-1.5">
                <div className="flex gap-1.5">
                  <input
                    value={newFieldName}
                    onChange={(e) => setNewFieldName(e.target.value)}
                    placeholder={t("ticket.fieldNamePlaceholder")}
                    className={FIELD}
                  />
                  <input
                    value={newFieldValue}
                    onChange={(e) => setNewFieldValue(e.target.value)}
                    placeholder={t("ticket.fieldValuePlaceholder")}
                    className={FIELD}
                  />
                </div>
                <div className="flex justify-end">
                  <button type="submit" className={ADD_BUTTON}>
                    {t("common.add")}
                  </button>
                </div>
              </form>
            </div>

            <div>
              <SectionTitle title={t("ticket.section.dependencies")} />
              <div className="space-y-1">
                {blockedByKeys.map((key) => (
                  <div key={key} className="group flex items-center gap-2 rounded-md px-1 py-1 hover:bg-slate-800/50">
                    <Lock className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                    <span className="font-mono text-sm text-slate-300">{key}</span>
                    <span className={`text-xs ${openBlockerKeys.includes(key) ? "text-red-400" : "text-green-500"}`}>
                      {openBlockerKeys.includes(key) ? t("ticket.blocking") : t("ticket.blockerDone")}
                    </span>
                    <button
                      onClick={() => handleRemoveDependency(key)}
                      className={`ml-auto opacity-0 group-hover:opacity-100 ${REMOVE_BUTTON}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
                {blockedByKeys.length === 0 && <div className="px-1 text-xs text-slate-600">{t("ticket.noBlockers")}</div>}
              </div>
              <form onSubmit={handleAddDependency} className="mt-2 flex gap-1.5">
                <input
                  value={newBlocker}
                  onChange={(e) => setNewBlocker(e.target.value)}
                  placeholder={t("ticket.blockerPlaceholder")}
                  className={FIELD}
                />
                <button type="submit" className={ADD_BUTTON}>
                  {t("common.add")}
                </button>
              </form>
              {depError && <p className="mt-1 text-xs text-red-400">{depError}</p>}
            </div>

            <div>
              <SectionTitle title={t("ticket.section.links")} />
              <div className="space-y-1">
                {links.map((link) => (
                  <div
                    key={`${link.type}-${link.direction ?? ""}-${link.key}`}
                    className="group flex items-center gap-2 rounded-md px-1 py-1 hover:bg-slate-800/50"
                  >
                    <Link2 className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                    <span className="text-xs text-slate-500">{linkLabel(link)}</span>
                    <span className="font-mono text-sm text-slate-300">{link.key}</span>
                    <button
                      onClick={() => handleRemoveLink(link)}
                      className={`ml-auto opacity-0 group-hover:opacity-100 ${REMOVE_BUTTON}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
                {links.length === 0 && <div className="px-1 text-xs text-slate-600">{t("ticket.noLinks")}</div>}
              </div>
              <form onSubmit={handleAddLink} className="mt-2 flex gap-1.5">
                <select
                  value={newLinkType}
                  onChange={(e) => setNewLinkType(e.target.value)}
                  className={`${PILL} w-28 shrink-0`}
                >
                  <option value="relates_to">{t("ticket.linkRelates")}</option>
                  <option value="duplicates">{t("ticket.linkDuplicates")}</option>
                </select>
                <input
                  value={newLinkTarget}
                  onChange={(e) => setNewLinkTarget(e.target.value)}
                  placeholder={t("ticket.linkPlaceholder")}
                  className={FIELD}
                />
                <button type="submit" className={ADD_BUTTON}>
                  {t("common.add")}
                </button>
              </form>
              {linkError && <p className="mt-1 text-xs text-red-400">{linkError}</p>}
            </div>
          </aside>
        </div>
      </div>
    </div>
  );
}
