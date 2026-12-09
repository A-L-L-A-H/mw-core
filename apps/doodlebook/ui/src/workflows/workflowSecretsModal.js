window.app = window.app || {};
window.app.modals = window.app.modals || {};

/**
 * Opens the project-scoped workflow secrets management modal.
 */
window.app.modals.openWorkflowSecrets = function(modalSettings = {}) {
    const modal = workflowSecretsModal(modalSettings);
    document.body.appendChild(modal);
    app.modals.open(modal);
};

function workflowSecretsModal(modalSettings) {
    const formId = "workflowSecrets" + app.utils.randomString();
    let modal;

    const data = store({
        isLoading: true,
        isSaving: false,
        secrets: [],
        newKey: "",
        newValue: "",
        newDescription: "",
    });

    async function load() {
        data.isLoading = true;
        try {
            const projectId = app.store.activeProject?.id;
            if (!projectId) {
                data.secrets = [];
            } else {
                data.secrets = await app.pb.collection("workflowSecrets").getFullList({
                    sort: "key",
                    filter: app.pb.filter("project={:id}", { id: projectId }),
                    requestKey: "workflowSecrets",
                });
            }
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err, false);
                data.isLoading = false;
            }
        }
    }

    async function addSecret() {
        if (data.isSaving || !app.store.activeProject?.id) return;
        const key = (data.newKey || "").trim().toUpperCase();
        const value = data.newValue || "";
        if (!key || !value) return;
        if (!/^[A-Z0-9_]+$/.test(key)) {
            app.toasts.error("Key must contain only uppercase letters, digits and underscores.");
            return;
        }
        data.isSaving = true;
        try {
            const created = await app.pb.collection("workflowSecrets").create({
                project: app.store.activeProject.id,
                key,
                value,
                description: data.newDescription || "",
            });
            data.secrets.push(created);
            data.secrets.sort((a, b) => a.key.localeCompare(b.key));
            data.newKey = "";
            data.newValue = "";
            data.newDescription = "";
            app.toasts.success("Secret stored");
            modalSettings?.onchange?.(created);
            data.isSaving = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err);
                data.isSaving = false;
            }
        }
    }

    async function deleteSecret(secret) {
        app.modals.confirm(`Delete secret ${secret.key}?`, async () => {
            try {
                await app.pb.collection("workflowSecrets").delete(secret.id);
                data.secrets = data.secrets.filter((s) => s.id != secret.id);
                app.toasts.success("Secret deleted");
                modalSettings?.onchange?.(secret);
            } catch (err) {
                if (!err?.isAbort) app.checkApiError(err);
            }
        });
    }

    modal = t.div(
        {
            pbEvent: "workflowSecretsModal",
            className: "modal workflow-secrets-modal",
            onbeforeopen: () => load(),
            onafterclose: (el) => el?.remove(),
        },
        t.header(
            { className: "modal-header" },
            t.h5({ className: "modal-title" }, "Workflow secrets"),
        ),
        t.form(
            {
                id: formId,
                className: "modal-content",
                inert: () => data.isLoading,
                onsubmit: (e) => { e.preventDefault(); addSecret(); },
            },
            t.div(
                { className: "txt-sm txt-hint m-b-10" },
                "Secrets are project-scoped, maintainer-only and available in workflows as ",
                t.code(null, "{{$secrets.KEY}}"),
                " or ",
                t.code(null, "$secrets.KEY"),
                " in JavaScript nodes.",
            ),
            t.div(
                { className: "grid sm" },
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".key" }, "Key*"),
                        t.input({
                            type: "text",
                            id: formId + ".key",
                            placeholder: "API_TOKEN",
                            value: () => data.newKey,
                            oninput: (e) => data.newKey = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-6" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".description" }, "Description"),
                        t.input({
                            type: "text",
                            id: formId + ".description",
                            placeholder: "Optional note",
                            value: () => data.newDescription,
                            oninput: (e) => data.newDescription = e.target.value,
                        }),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label({ htmlFor: formId + ".value" }, "Value*"),
                        t.input({
                            type: "password",
                            id: formId + ".value",
                            placeholder: "Secret value",
                            value: () => data.newValue,
                            oninput: (e) => data.newValue = e.target.value,
                        }),
                    ),
                ),
            ),
            t.button(
                {
                    type: "submit",
                    "html-form": formId,
                    className: () => `btn sm ${data.isSaving ? "loading" : ""}`,
                    disabled: () => data.isSaving || !data.newKey.trim() || !data.newValue,
                },
                t.i({ className: "ri-add-line", ariaHidden: true }),
                t.span({ textContent: "Add secret" }),
            ),
            t.hr({ className: "sm m-t-20 m-b-10" }),
            t.div(
                { className: "workflow-secrets-list" },
                () => {
                    if (data.isLoading) return t.span({ className: "loader" });
                    if (!data.secrets.length) return t.div({ className: "txt-hint" }, "No secrets for this project yet.");
                    return data.secrets.map((secret) => t.div(
                        { className: "workflow-secret-item" },
                        t.div(
                            { className: "flex-fill" },
                            t.strong({ textContent: secret.key }),
                            () => secret.description && t.div({ className: "txt-sm txt-hint", textContent: secret.description }),
                        ),
                        t.button(
                            {
                                type: "button",
                                className: "btn circle sm danger transparent",
                                title: "Delete secret",
                                onclick: () => deleteSecret(secret),
                            },
                            t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }),
                        ),
                    ));
                },
            ),
        ),
        t.footer(
            { className: "modal-footer" },
            t.button(
                { type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) },
                t.span({ textContent: "Close" }),
            ),
        ),
    );

    return modal;
}
