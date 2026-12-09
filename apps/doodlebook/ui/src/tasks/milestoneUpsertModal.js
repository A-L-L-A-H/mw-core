window.app = window.app || {};
window.app.modals = window.app.modals || {};

/**
 * Opens the create/edit modal for a milestone (sprint).
 */
window.app.modals.openMilestoneUpsert = function(idOrMilestone = null, modalSettings = {}) {
    const modal = milestoneUpsertModal(idOrMilestone, modalSettings);
    if (!modal) return;
    document.body.appendChild(modal);
    app.modals.open(modal);
};

function milestoneUpsertModal(idOrMilestone, modalSettings) {
    const formId = "milestoneUpsert" + app.utils.randomString();
    let modal;

    const modalData = store({
        isLoading: true,
        isSaving: false,
        milestone: { status: "open" },
        get isNew() {
            return !modalData.milestone.id;
        },
    });

    async function init() {
        const id = typeof idOrMilestone == "string" ? idOrMilestone : idOrMilestone?.id || "";
        modalData.isLoading = true;
        try {
            if (id) {
                modalData.milestone = await app.pb.collection("milestones").getOne(id);
            } else {
                modalData.milestone = {
                    status: "open",
                    project: app.store.activeProject.id,
                    order: modalSettings.nextOrder || 0,
                };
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
        if (modalData.isSaving) return;
        modalData.isSaving = true;
        try {
            const payload = { ...modalData.milestone };
            for (const key of ["created", "updated", "collectionId", "collectionName", "expand"]) delete payload[key];

            const saved = modalData.isNew
                ? await app.pb.collection("milestones").create(payload)
                : await app.pb.collection("milestones").update(modalData.milestone.id, payload);

            app.toasts.success(modalData.isNew ? "Created milestone" : "Updated milestone");
            modalSettings?.onsave?.(saved);
            modalData.isSaving = false;
            app.modals.close(modal, true);
        } catch (err) {
            if (!err?.isAbort) {
                modalData.isSaving = false;
                app.checkApiError(err);
            }
        }
    }

    function remove() {
        if (modalData.isNew || modalData.isSaving) return;
        app.modals.confirm(
            `Delete milestone "${modalData.milestone.title}"? Related tasks will remain without a milestone.`,
            async () => {
                try {
                    await app.pb.collection("milestones").delete(modalData.milestone.id);
                    app.toasts.success("Deleted milestone");
                    modalSettings?.ondelete?.(modalData.milestone);
                    app.modals.close(modal, true);
                } catch (err) {
                    if (!err?.isAbort) app.checkApiError(err);
                }
            },
        );
    }

    modal = t.div(
        {
            pbEvent: "milestoneUpsertModal",
            className: "modal milestone-upsert-modal",
            inert: () => modalData.isSaving,
            onbeforeopen: () => init(),
            onafterclose: (el) => el?.remove(),
        },
        t.header(
            { className: "modal-header" },
            t.div(
                { className: "flex" },
                t.h5({ className: "modal-title" }, () => modalData.isNew ? "New milestone / sprint" : "Edit milestone"),
                () => !modalData.isNew && app.store.hasMaintainerAuth && t.button(
                    {
                        type: "button",
                        className: "btn circle sm danger transparent",
                        title: "Delete milestone",
                        onclick: remove,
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
                            value: () => modalData.milestone.title || "",
                            oninput: (e) => modalData.milestone.title = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".dueDate" }, "Due date"),
                        t.input({
                            type: "date",
                            id: formId + ".dueDate",
                            value: () => (modalData.milestone.dueDate || "").substring(0, 10),
                            onchange: (e) => modalData.milestone.dueDate = e.target.value || null,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Status"),
                        app.components.select({
                            options: [
                                { value: "open", label: "Open" },
                                { value: "closed", label: "Closed" },
                            ],
                            value: () => modalData.milestone.status,
                            onchange: (opts) => modalData.milestone.status = opts[0]?.value || "open",
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Description"),
                        t.textarea({
                            rows: 4,
                            value: () => modalData.milestone.description || "",
                            oninput: (e) => modalData.milestone.description = e.target.value,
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
            t.button(
                {
                    type: "submit",
                    "html-form": formId,
                    className: () => `btn ${modalData.isLoading || modalData.isSaving ? "loading" : ""}`,
                },
                t.span({ textContent: () => modalData.isNew ? "Create" : "Save changes" }),
            ),
        ),
    );

    return modal;
}
