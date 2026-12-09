window.app = window.app || {};
window.app.modals = window.app.modals || {};

/**
 * Opens the create modal for a code review.
 */
window.app.modals.openReviewCreate = function(modalSettings = {}) {
    const modal = reviewCreateModal(modalSettings);
    if (!modal) return;

    document.body.appendChild(modal);
    app.modals.open(modal);
};

function reviewCreateModal(modalSettings) {
    const formId = "reviewCreate" + app.utils.randomString();

    const data = store({
        isLoading: true,
        isSaving: false,
        repositories: [],
        tasks: [],
        review: {
            repository: "",
            sourceBranch: "",
            targetBranch: "main",
            title: "",
            description: "",
            linkedTask: "",
        },
    });

    async function init() {
        data.isLoading = true;
        try {
            const [repos, tasks] = await Promise.all([
                app.pb.collection("repositories").getFullList({
                    sort: "order",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                    requestKey: "reviewRepos",
                }),
                app.pb.collection("tasks").getFullList({
                    sort: "-created",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                    requestKey: "reviewTasks",
                }),
            ]);
            data.repositories = repos;
            data.tasks = tasks;
            data.review.targetBranch = "main";
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err);
                data.isLoading = false;
                setTimeout(() => app.modals.close(modal, true), 0);
            }
        }
    }

    async function save() {
        if (data.isSaving) return;
        data.isSaving = true;

        try {
            const payload = { ...data.review };
            for (const key of ["expand", "created", "updated", "collectionId", "collectionName"]) {
                delete payload[key];
            }
            payload.project = app.store.activeProject.id;
            payload.author = app.store.user.id;
            payload.status = "open";

            const saved = await app.pb.collection("reviews").create(payload);
            app.toasts.success("Created review " + saved.id);
            modalSettings?.onsave?.(saved);
            app.modals.close(modal, true);
        } catch (err) {
            if (!err?.isAbort) {
                data.isSaving = false;
                app.checkApiError(err);
            }
        }
    }

    const selectOption = (record) => ({ value: record.id, label: record.title || record.name || record.username || record.id });

    const modal = t.div(
        {
            pbEvent: "reviewCreateModal",
            className: "modal review-create-modal",
            inert: () => data.isSaving,
            onbeforeopen: () => init(),
            onafterclose: (el) => el?.remove(),
        },
        t.header(
            { className: "modal-header" },
            t.h5({ className: "modal-title" }, () => data.isLoading ? t.span({ className: "loader" }) : "New code review"),
        ),
        t.form(
            {
                id: formId,
                className: "modal-content",
                inert: () => data.isLoading || data.isSaving,
                onsubmit: (e) => { e.preventDefault(); save(); },
            },
            t.div(
                { className: "grid sm" },
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".repository" }, "Repository*"),
                        app.components.select({
                            options: () => data.repositories.map(selectOption),
                            disabled: () => data.isLoading,
                            value: () => data.review.repository || "",
                            placeholder: "Select repository",
                            onchange: (opts) => data.review.repository = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".sourceBranch" }, "Source branch*"),
                        t.input({
                            type: "text",
                            id: formId + ".sourceBranch",
                            name: "sourceBranch",
                            required: true,
                            disabled: () => data.isLoading,
                            placeholder: "feature/my-branch",
                            value: () => data.review.sourceBranch || "",
                            oninput: (e) => data.review.sourceBranch = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".targetBranch" }, "Target branch"),
                        t.input({
                            type: "text",
                            id: formId + ".targetBranch",
                            name: "targetBranch",
                            disabled: () => data.isLoading,
                            value: () => data.review.targetBranch || "main",
                            oninput: (e) => data.review.targetBranch = e.target.value,
                        }),
                    ),
                ),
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
                            disabled: () => data.isLoading,
                            placeholder: "Brief description of changes",
                            value: () => data.review.title || "",
                            oninput: (e) => data.review.title = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".linkedTask" }, "Linked task (optional)"),
                        app.components.select({
                            options: () => data.tasks.map((t) => ({ value: t.id, label: "#" + app.utils.partialId(t.id, "-") + " " + t.title })),
                            disabled: () => data.isLoading,
                            value: () => data.review.linkedTask || "",
                            placeholder: "No linked task",
                            onchange: (opts) => data.review.linkedTask = opts[0]?.value || "",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".description" }, "Description (Markdown)"),
                        app.components.contentWithFilesEditor({
                            record: () => data.review,
                            disabled: () => data.isLoading,
                            placeholder: "Describe the changes...",
                        }),
                    ),
                ),
            ),
        ),
        t.footer(
            { className: "modal-footer" },
            t.button(
                { type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) },
                t.span({ textContent: "Cancel" }),
            ),
            t.button({
                type: "submit",
                "html-form": formId,
                className: () => `btn ${data.isLoading || data.isSaving ? "loading" : ""}`,
                disabled: () => data.isLoading || data.isSaving,
            }, t.span({ textContent: "Create review" })),
        ),
    );

    return modal;
}