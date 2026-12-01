import { useState } from "react";
import { Circle, X } from "lucide-react";
import type { TicketInput, Project, Team } from "../api/client";
import { parseTags } from "../lib/tags";
import { priorityLabel } from "../lib/statuses";
import { t } from "../lib/i18n";

const PRIORITIES = ["urgent", "high", "medium", "low"];

export default function CreateTicketModal({
  projects,
  teams,
  defaultStatus,
  onClose,
  onCreate,
}: {
  projects: Project[];
  teams: Team[];
  defaultStatus?: string;
  onClose: () => void;
  // subtasks — titles of the checklist items, created right after the ticket
  onCreate: (data: TicketInput, subtasks: string[]) => void;
}) {
  const [projectId, setProjectId] = useState(projects[0]?.id || "");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [priority, setPriority] = useState("medium");
  const [dueDate, setDueDate] = useState("");
  const [teamId, setTeamId] = useState("");
  const [tags, setTags] = useState("");
  const [subtasks, setSubtasks] = useState<string[]>([]);
  const [addingSubtask, setAddingSubtask] = useState(false);
  const [subtaskDraft, setSubtaskDraft] = useState("");

  // Moves the typed subtask into the list; the input stays open for the next one
  const commitSubtaskDraft = () => {
    const value = subtaskDraft.trim();
    if (value) setSubtasks((prev) => [...prev, value]);
    setSubtaskDraft("");
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim() || !projectId) return;
    const pending = subtaskDraft.trim() ? [...subtasks, subtaskDraft.trim()] : subtasks;
    onCreate(
      {
        projectId,
        title,
        description,
        priority,
        status: defaultStatus || "todo",
        dueDate: dueDate || undefined,
        teamId: teamId || undefined,
        labels: parseTags(tags),
      },
      pending
    );
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm">
      <form
        onSubmit={handleSubmit}
        className="w-full max-w-lg bg-slate-900 border border-slate-700 rounded-xl p-6 space-y-5"
      >
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold text-white">{t("ticket.create.title")}</h2>
          <button
            type="button"
            onClick={onClose}
            className="text-slate-500 hover:text-slate-300 transition-colors"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="space-y-4">
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">
              {t("ticket.create.project")}
            </label>
            <select
              value={projectId}
              onChange={(e) => setProjectId(e.target.value)}
              required
              className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:ring-1 focus:ring-blue-500"
            >
              <option value="">{t("ticket.create.selectProject")}</option>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.icon} {p.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">
              {t("ticket.create.titleLabel")}
            </label>
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={t("ticket.create.titlePlaceholder")}
              required
              className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5">
              {t("ticket.create.description")}
            </label>
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={3}
              placeholder={t("ticket.create.descriptionPlaceholder")}
              className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500 resize-none"
            />
          </div>

          <div className="grid grid-cols-3 gap-4">
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {t("ticket.create.priority")}
              </label>
              <select
                value={priority}
                onChange={(e) => setPriority(e.target.value)}
                className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:ring-1 focus:ring-blue-500"
              >
                {PRIORITIES.map((p) => (
                  <option key={p} value={p}>
                    {priorityLabel(p)}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {t("ticket.create.dueDate")}
              </label>
              <input
                type="date"
                value={dueDate}
                onChange={(e) => setDueDate(e.target.value)}
                className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:ring-1 focus:ring-blue-500"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5">
                {t("ticket.create.team")}
              </label>
              <select
                value={teamId}
                onChange={(e) => setTeamId(e.target.value)}
                className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:ring-1 focus:ring-blue-500"
              >
                <option value="">{t("common.none")}</option>
                {teams.map((tm) => (
                  <option key={tm.id} value={tm.id}>
                    {tm.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </div>

        <div>
            <label className="block text-xs font-medium text-slate-500 mb-1.5">
              {t("ticket.create.tags")}
            </label>
            <input
              value={tags}
              onChange={(e) => {
                setTags(e.target.value);
                void 0;
              }}
              placeholder={t("ticket.create.tagsPlaceholder")}
              className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-sm text-white placeholder:text-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500"
            />
          </div>
        <div>
          <label className="block text-xs font-medium text-slate-500 mb-1.5">{t("ticket.create.subtasks")}</label>
          <div className="space-y-1">
            {subtasks.map((item, i) => (
              <div key={i} className="flex items-center gap-2.5 group px-2 py-1 rounded-md hover:bg-slate-800/50">
                <Circle className="w-4 h-4 shrink-0 text-slate-600" />
                <span className="flex-1 text-sm text-slate-300">{item}</span>
                <button
                  type="button"
                  onClick={() => setSubtasks((prev) => prev.filter((_, j) => j !== i))}
                  className="text-slate-600 hover:text-red-400 transition-colors"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
            ))}
          </div>
          {addingSubtask ? (
            <input
              autoFocus
              value={subtaskDraft}
              onChange={(e) => setSubtaskDraft(e.target.value)}
              placeholder={t("ticket.addSubtaskPlaceholder")}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  commitSubtaskDraft();
                } else if (e.key === "Escape") {
                  setSubtaskDraft("");
                  setAddingSubtask(false);
                }
              }}
              onBlur={() => {
                commitSubtaskDraft();
                setAddingSubtask(false);
              }}
              className="mt-1 w-full bg-slate-800 border border-slate-700 rounded-lg px-2.5 py-1.5 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-blue-500"
            />
          ) : (
            <button
              type="button"
              onClick={() => setAddingSubtask(true)}
              className="mt-1 inline-flex items-center gap-1 text-sm text-blue-400 hover:text-blue-300 transition-colors"
            >
              {t("ticket.addSubtaskRow")}
            </button>
          )}
        </div>
        <div className="flex justify-end gap-3 pt-2">
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2 text-sm text-slate-400 hover:text-white transition-colors"
          >
            {t("common.cancel")}
          </button>
          <button
            type="submit"
            className="px-4 py-2 text-sm font-medium bg-blue-600 hover:bg-blue-500 text-white rounded-lg transition-colors"
          >
            {t("ticket.create.submit")}
          </button>
        </div>
      </form>
    </div>
  );
}
