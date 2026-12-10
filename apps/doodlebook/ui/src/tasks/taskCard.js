window.app = window.app || {};
window.app.components = window.app.components || {};

const typeIcons = {
    task: "ri-checkbox-line",
    ticket: "ri-ticket-2-line",
    bug: "ri-bug-line",
    feature: "ri-sparkling-2-line",
};

const priorityIcons = {
    low: "ri-arrow-down-line",
    medium: "ri-equal-line",
    high: "ri-arrow-up-line",
    urgent: "ri-alarm-warning-line",
};

export function taskCard(task, opts = {}) {
    const compact = !!opts.compact;

    const resolvedLabels = () => {
        if (Array.isArray(task.expand?.labels) && task.expand.labels.length) {
            return task.expand.labels;
        }
        if (Array.isArray(task.labels) && task.labels.length) {
            return task.labels
                .map((idOrObj) => typeof idOrObj == "object" ? idOrObj : app.store.activeProjectLabels.find((l) => l.id == idOrObj))
                .filter(Boolean);
        }
        return [];
    };

    return t.div(
        {
            className: "task-card",
            "html-data-id": task.id,
            onclick: (e) => {
                if (e.target.closest("button, a, input")) return;
                app.modals.openTaskUpsert(task, {
                    onsave: () => document.dispatchEvent(new CustomEvent("tasks:refresh")),
                    ondelete: () => document.dispatchEvent(new CustomEvent("tasks:refresh")),
                });
            },
        },
        t.div(
            { className: "task-card-top" },
            t.span(
                { className: "task-type-icon", ariaLabel: app.attrs.tooltip(app.utils.sentenize(task.type, false), "top") },
                t.i({ className: typeIcons[task.type] || "ri-checkbox-line", ariaHidden: true }),
            ),
            t.span({ className: "task-number", textContent: "#" + app.utils.partialId(task.id, "-") }),
            () => task.commitRef && t.span(
                { 
                    className: "task-commit-badge", 
                    title: "Linked commit: " + task.commitRef,
                    onclick: (e) => {
                        e.stopPropagation();
                        const repo = task.expand?.repository;
                        if (repo && app.store.activeProject) {
                            app.modals.openCommitDiff(app.store.activeProject, repo, { hash: task.commitRef });
                        }
                    },
                    style: { cursor: "pointer" },
                },
                t.i({ className: "ri-git-commit-line", ariaHidden: true }),
                t.span({ textContent: task.commitRef.substring(0, 7) }),
            ),
            () => task.discussion && t.span(
                { className: "task-discussion-badge", title: "Linked discussion #" + app.utils.partialId(task.discussion) },
                t.i({ className: "ri-question-answer-line", ariaHidden: true }),
            ),
            t.div({ className: "flex-fill" }),
            t.span(
                { className: `task-priority priority-${task.priority}`, ariaLabel: app.attrs.tooltip("Priority: " + app.utils.sentenize(task.priority, false), "top") },
                t.i({ className: priorityIcons[task.priority] || "ri-equal-line", ariaHidden: true }),
            ),
        ),
        t.div({ className: "task-card-title", textContent: task.title }),
        () => {
            if (compact) return;
            const labels = resolvedLabels();
            if (!labels.length && !task.dueDate && !task.assignee) return;

            return t.div(
                { className: "task-card-meta" },
                () => {
                    if (!labels.length) return;
                    return t.div(
                        { className: "task-labels" },
                        labels.map((label) => t.span({
                            className: "task-label",
                            style: () => `--labelColor: ${label.color || "#888"}`,
                            textContent: label.name,
                        })),
                    );
                },
                t.div({ className: "flex-fill" }),
                () => {
                    if (!task.dueDate) return;
                    const overdue = new Date(task.dueDate.replace(" ", "T")) < new Date();
                    return t.span(
                        { className: `task-due ${overdue ? "overdue" : ""}`, title: "Due date" },
                        t.i({ className: "ri-calendar-line", ariaHidden: true }),
                        t.span({ textContent: app.utils.toLocalDatetime(task.dueDate).substring(0, 10) }),
                    );
                },
                () => {
                    if (!task.assignee) return;
                    return app.components.userAvatar({ user: task.expand?.assignee || {}, className: "xs" });
                },
            );
        },
    );
}

export const taskTypeOptions = [
    { value: "task", label: "Task" },
    { value: "ticket", label: "Ticket" },
    { value: "bug", label: "Bug" },
    { value: "feature", label: "Feature" },
];

export const taskStatusOptions = [
    { value: "backlog", label: "Backlog" },
    { value: "todo", label: "To Do" },
    { value: "in_progress", label: "In Progress" },
    { value: "review", label: "In Review" },
    { value: "done", label: "Done" },
    { value: "canceled", label: "Canceled" },
];

export const taskPriorityOptions = [
    { value: "low", label: "Low" },
    { value: "medium", label: "Medium" },
    { value: "high", label: "High" },
    { value: "urgent", label: "Urgent" },
];

export const kanbanColumns = taskStatusOptions.filter((o) => o.value != "canceled");
