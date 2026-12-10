window.app = window.app || {};
window.app.modals = window.app.modals || {};

import { taskTypeOptions, taskStatusOptions, taskPriorityOptions } from "./taskCard";

const defaultTask = {
    type: "task",
    status: "todo",
    priority: "medium",
};

/**
 * Opens the create/edit modal for a task or ticket.
 *
 * @param {Object|string|null} idOrTask
 * @param {Object} [modalSettings]
 */
window.app.modals.openTaskUpsert = function(idOrTask = null, modalSettings = {}) {
    app.store.errors = null;

    const modal = taskUpsertModal(idOrTask, modalSettings);
    if (!modal) return;

    document.body.appendChild(modal);
    app.modals.open(modal);
};

function taskUpsertModal(idOrTask, modalSettings) {
    const formId = "taskUpsert" + app.utils.randomString();

    let modal;

    const modalData = store({
        isLoading: true,
        isSaving: false,
        original: {},
        task: { ...defaultTask },
        milestones: [],
        users: [],
        labels: [],
        repositories: [],
        discussions: [],
        comments: [],
        newComment: "",
        isPostingComment: false,
        get isNew() {
            return app.utils.isEmpty(modalData.original?.id);
        },
        get canEditAll() {
            return app.store.hasMaintainerAuth;
        },
        get canEditContent() {
            if (!app.store.user?.id) return false;
            if (modalData.isNew || app.store.hasMaintainerAuth) return true;
            return modalData.original?.author == app.store.user.id;
        },
    });

    async function init() {
        modalData.isLoading = true;

        const taskId = typeof idOrTask == "string" ? idOrTask : idOrTask?.id || "";

        try {
            const [
                milestones,
                users,
                labels,
                repositories,
                discussions,
            ] = await Promise.all([
                app.pb.collection("milestones").getFullList({
                    sort: "order",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                }),
                app.pb.collection("users").getFullList({ sort: "username", requestKey: "taskUsers" }),
                app.pb.collection("labels").getFullList({
                    sort: "order",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                }),
                app.pb.collection("repositories").getFullList({
                    sort: "order",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                }),
                app.pb.collection("discussions").getList(1, 50, {
                    sort: "-created",
                    filter: app.pb.filter("category.project={:id}", { id: app.store.activeProject.id }),
                }),
            ]);

            modalData.milestones = milestones;
            modalData.users = users;
            modalData.labels = labels;
            modalData.repositories = repositories;
            modalData.discussions = discussions.items || [];

            if (taskId) {
                const [task, comments] = await Promise.all([
                    app.pb.collection("tasks").getOne(taskId, { requestKey: "taskUpsert:" + taskId }),
                    app.pb.collection("taskComments").getFullList({
                        sort: "created",
                        expand: "author",
                        filter: app.pb.filter("task={:id}", { id: taskId }),
                        requestKey: "taskComments:" + taskId,
                    }).catch(() => []),
                ]);
                modalData.original = structuredClone(task);
                modalData.task = task;
                modalData.comments = comments;
            } else {
                const initial = typeof idOrTask == "object" && idOrTask ? idOrTask : {};
                modalData.task = {
                    ...defaultTask,
                    ...initial,
                    project: app.store.activeProject.id,
                    author: app.store.user?.id,
                };
                modalData.original = {};
                modalData.comments = [];
            }
            modalData.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err);
                modalData.isLoading = false;
                setTimeout(() => app.modals.close(modal, true), 0);
            }
        }
    }

    async function save() {
        if (modalData.isSaving || !modalData.canEditContent) return;
        modalData.isSaving = true;

        try {
            const payload = { ...modalData.task };
            if (Array.isArray(payload._filesToDelete) && Array.isArray(payload.files)) {
                payload.files = payload.files.filter((f) => !payload._filesToDelete.includes(f));
            }
            for (const key of ["expand", "created", "updated", "collectionId", "collectionName", "_filesToDelete"]) {
                delete payload[key];
            }

            // restrict non-maintainer payloads to permitted fields
            if (!modalData.canEditAll) {
                for (const k of ["assignee", "milestone", "labels", "commitRef", "order"]) {
                    delete payload[k];
                }
                if (!modalData.isNew) {
                    for (const k of ["status", "priority", "project", "author"]) {
                        delete payload[k];
                    }
                }
            }

            const saved = modalData.isNew
                ? await app.pb.collection("tasks").create(payload)
                : await app.pb.collection("tasks").update(modalData.original.id, payload);

            app.toasts.success(modalData.isNew ? "Created task/ticket " + saved.id : "Updated task/ticket " + saved.id);
            modalSettings?.onsave?.(saved, modalData.isNew);
            modalData.isSaving = false;
            app.modals.close(modal, true);
        } catch (err) {
            if (!err?.isAbort) {
                modalData.isSaving = false;
                app.checkApiError(err);
            }
        }
    }

    function removeTask() {
        if (modalData.isNew || modalData.isSaving || !modalData.canEditContent) return;
        app.modals.confirm(
            `Delete "${modalData.task.title}" (#${app.utils.partialId(modalData.task.id, "-")})?`,
            async () => {
                try {
                    await app.pb.collection("tasks").delete(modalData.original.id);
                    app.toasts.success("Deleted task/ticket");
                    modalSettings?.ondelete?.(modalData.original);
                    app.modals.close(modal, true);
                } catch (err) {
                    if (!err?.isAbort) app.checkApiError(err);
                }
            },
        );
    }

    async function postComment() {
        const text = (modalData.newComment || "").trim();
        if (!text || modalData.isPostingComment || !app.store.user?.id || modalData.isNew) return;
        modalData.isPostingComment = true;
        try {
            const created = await app.pb.collection("taskComments").create({
                task: modalData.original.id,
                author: app.store.user.id,
                content: text,
            }, { expand: "author" });
            modalData.comments.push(created);
            modalData.newComment = "";
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        } finally {
            modalData.isPostingComment = false;
        }
    }

    function deleteComment(comment) {
        app.modals.confirm("Delete this comment?", async () => {
            try {
                await app.pb.collection("taskComments").delete(comment.id);
                modalData.comments = modalData.comments.filter((c) => c.id != comment.id);
            } catch (err) {
                if (!err?.isAbort) app.checkApiError(err);
            }
        });
    }

    const selectOption = (record) => ({ value: record.id, label: record.title || record.name || record.username || record.id });

    modal = t.div(
        {
            pbEvent: "taskUpsertModal",
            className: "modal task-upsert-modal",
            inert: () => modalData.isSaving,
            onbeforeopen: () => init(),
            onafterclose: (el) => el?.remove(),
        },
        t.header(
            { className: "modal-header" },
            t.div(
                { className: "flex" },
                t.h5(
                    { className: "modal-title" },
                    () => modalData.isLoading
                        ? t.span({ className: "loader" })
                        : (modalData.isNew ? "New task / ticket" : "#" + app.utils.partialId(modalData.task.id, "-") + " — " + (modalData.task.title || "")),
                ),
                () => !modalData.isNew && modalData.canEditContent && t.button(
                    {
                        type: "button",
                        className: "btn circle sm danger transparent",
                        title: "Delete task",
                        onclick: removeTask,
                    },
                    t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }),
                ),
            ),
        ),
        t.form(
            {
                id: formId,
                className: "modal-content",
                inert: () => modalData.isLoading || modalData.isSaving,
                onsubmit: (e) => { e.preventDefault(); save(); },
            },
            t.div(
                { className: "grid sm" },
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".title" }, "Title*"),
                        t.input({
                            type: "text",
                            id: formId + ".title",
                            name: "title",
                            required: true,
                            disabled: () => !modalData.canEditContent,
                            value: () => modalData.task.title || "",
                            oninput: (e) => modalData.task.title = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Type"),
                        app.components.select({
                            options: taskTypeOptions,
                            disabled: () => !modalData.canEditContent,
                            value: () => modalData.task.type,
                            onchange: (opts) => modalData.task.type = opts[0]?.value || "task",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Status"),
                        app.components.select({
                            options: taskStatusOptions,
                            disabled: () => !modalData.canEditAll && !modalData.isNew,
                            value: () => modalData.task.status,
                            onchange: (opts) => modalData.task.status = opts[0]?.value || "todo",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Priority"),
                        app.components.select({
                            options: taskPriorityOptions,
                            disabled: () => !modalData.canEditAll && !modalData.isNew,
                            value: () => modalData.task.priority,
                            onchange: (opts) => modalData.task.priority = opts[0]?.value || "medium",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Assignee"),
                        app.components.select({
                            options: () => modalData.users.map(selectOption),
                            disabled: () => !modalData.canEditAll,
                            value: () => modalData.task.assignee || "",
                            placeholder: "Unassigned",
                            onchange: (opts) => modalData.task.assignee = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Milestone / Sprint"),
                        app.components.select({
                            options: () => modalData.milestones.map(selectOption),
                            disabled: () => !modalData.canEditAll,
                            value: () => modalData.task.milestone || "",
                            placeholder: "No milestone",
                            onchange: (opts) => modalData.task.milestone = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".dueDate" }, "Due date"),
                        t.input({
                            type: "datetime-local",
                            id: formId + ".dueDate",
                            disabled: () => !modalData.canEditContent,
                            value: () => app.utils.toDatetimeLocalInputValue(modalData.task.dueDate),
                            onchange: (e) => modalData.task.dueDate = e.target.value ? app.utils.toRFC3339Datetime(e.target.value) : "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Labels"),
                        app.components.select({
                            max: 10,
                            disabled: () => !modalData.canEditAll,
                            options: () => modalData.labels.map(selectOption),
                            value: () => modalData.task.labels || [],
                            onchange: (opts) => modalData.task.labels = opts.map((o) => o.value),
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Repository"),
                        app.components.select({
                            options: () => modalData.repositories.map(selectOption),
                            disabled: () => !modalData.canEditContent,
                            value: () => modalData.task.repository || "",
                            placeholder: "No repository",
                            onchange: (opts) => modalData.task.repository = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Linked discussion"),
                        app.components.select({
                            options: () => modalData.discussions.map((d) => ({ value: d.id, label: "#" + app.utils.partialId(d.id) + " " + d.title })),
                            disabled: () => !modalData.canEditContent,
                            value: () => modalData.task.discussion || "",
                            placeholder: "No linked discussion",
                            onchange: (opts) => modalData.task.discussion = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".commitRef" }, "Commit reference"),
                        t.div({ className: "flex gap-sm" },
                            t.input({
                                type: "text",
                                id: formId + ".commitRef",
                                disabled: () => !modalData.canEditAll,
                                placeholder: "Optional commit hash (auto-populated by fixes #N)",
                                value: () => modalData.task.commitRef || "",
                                oninput: (e) => modalData.task.commitRef = e.target.value,
                                style: { flex: 1 },
                            }),
                            () => modalData.task.commitRef && modalData.task.repository && t.button({
                                type: "button",
                                className: "btn sm secondary",
                                title: "View commit diff",
                                onclick: () => {
                                    const repo = modalData.repositories.find(r => r.id == modalData.task.repository);
                                    if (repo && app.store.activeProject) {
                                        app.modals.openCommitDiff(app.store.activeProject, repo, { hash: modalData.task.commitRef });
                                    }
                                },
                            }, t.i({ className: "ri-git-commit-line", ariaHidden: true })),
                        ),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Description & attachments"),
                        app.components.contentWithFilesEditor({
                            record: () => modalData.task,
                            disabled: () => !modalData.canEditContent,
                            placeholder: "Describe the task or ticket (Markdown supported)...",
                        }),
                    ),
                ),
                // task comments section (existing tasks)
                () => !modalData.isNew && t.div(
                    { className: "col-sm-12 task-comments-section" },
                    t.hr({ className: "sm" }),
                    t.h6({ className: "m-b-10" }, () => `Comments (${modalData.comments.length})`),
                    t.div(
                        { className: "task-comments-list" },
                        () => modalData.comments.map((comment) => {
                            const author = comment.expand?.author || {};
                            const canDelete = app.store.hasMaintainerAuth || app.store.user?.id == comment.author;
                            return t.div(
                                { className: "task-comment-item" },
                                t.div(
                                    { className: "task-comment-header" },
                                    app.components.userAvatar({ user: author, className: "xs" }),
                                    t.strong({ textContent: author.username || "User" }),
                                    t.span({ className: "txt-sm txt-hint", textContent: app.utils.sinceNow(comment.created) }),
                                    t.div({ className: "flex-fill" }),
                                    () => canDelete && t.button({
                                        type: "button",
                                        className: "btn circle sm secondary transparent",
                                        title: "Delete comment",
                                        onclick: () => deleteComment(comment),
                                    }, t.i({ className: "ri-delete-bin-7-line", ariaHidden: true })),
                                ),
                                app.components.markdownPreview({ content: comment.content }),
                            );
                        }),
                        () => !modalData.comments.length && t.div({ className: "txt-sm txt-hint m-b-10" }, "No comments yet."),
                    ),
                    () => app.store.user?.id && t.div(
                        { className: "task-comment-composer" },
                        t.div(
                            { className: "field" },
                            t.textarea({
                                rows: 2,
                                placeholder: "Write a comment...",
                                value: () => modalData.newComment,
                                oninput: (e) => modalData.newComment = e.target.value,
                            }),
                        ),
                        t.button(
                            {
                                type: "button",
                                className: () => `btn sm secondary m-t-10 ${modalData.isPostingComment ? "loading" : ""}`,
                                disabled: () => modalData.isPostingComment || !modalData.newComment.trim(),
                                onclick: postComment,
                            },
                            t.i({ className: "ri-chat-3-line", ariaHidden: true }),
                            t.span({ textContent: "Add comment" }),
                        ),
                    ),
                ),
            ),
        ),
        t.footer(
            { className: "modal-footer" },
            t.button(
                { type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) },
                t.span({ textContent: "Close" }),
            ),
            () => modalData.canEditContent && t.button(
                {
                    type: "submit",
                    "html-form": formId,
                    className: () => `btn ${modalData.isLoading || modalData.isSaving ? "loading" : ""}`,
                    disabled: () => modalData.isLoading || modalData.isSaving,
                },
                t.span({ textContent: () => modalData.isNew ? "Create" : "Save changes" }),
            ),
        ),
    );

    return modal;
}
