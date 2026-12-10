import { taskCard, kanbanColumns, taskTypeOptions, taskPriorityOptions } from "./taskCard";

const defaultExpand = "author,assignee,labels,milestone,repository";

export function pageTasks(route) {
    const data = store({
        isLoading: true,
        view: ["board", "list", "milestones"].includes(route.query.view?.[0]) ? route.query.view[0] : "board",
        tasks: [],
        milestones: [],
        labels: [],
        users: [],
        filter: {
            type: "",
            priority: "",
            milestone: "",
            assignee: "",
            search: "",
        },
        draggedTaskId: "",
        get tasksByStatus() {
            const map = {};
            for (const col of kanbanColumns) map[col.value] = [];
            for (const task of data.filteredTasks) {
                const status = task.status in map ? task.status : "backlog";
                map[status].push(task);
            }
            for (const key in map) map[key].sort((a, b) => (a.order || 0) - (b.order || 0));
            return map;
        },
        get filteredTasks() {
            let result = data.tasks;
            const f = data.filter;
            if (f.type) result = result.filter((t) => t.type == f.type);
            if (f.priority) result = result.filter((t) => t.priority == f.priority);
            if (f.milestone) result = result.filter((t) => t.milestone == f.milestone);
            if (f.assignee) result = result.filter((t) => t.assignee == f.assignee);
            if (f.search) {
                const s = f.search.toLowerCase();
                result = result.filter((t) => (t.title || "").toLowerCase().includes(s) || t.id.toLowerCase().includes(s));
            }
            return result;
        },
    });

    load();

    // open task modal automatically if route has /{project}/tasks/{numberId}
    if (route.params?.numberId && app.store.activeProject?.id) {
        setTimeout(() => {
            app.modals.openTaskUpsert(app.store.activeProject.id + "-" + route.params.numberId, {
                onsave: () => load(),
                ondelete: () => load(),
                onafterclose: () => {
                    if (window.location.pathname != app.store.activeProjectTasksURL) {
                        app.utils.replacePath(app.store.activeProjectTasksURL);
                    }
                },
            });
        }, 0);
    }

    async function load() {
        data.isLoading = true;
        try {
            const [tasks, milestones, labels, users] = await Promise.all([
                app.pb.collection("tasks").getFullList({
                    sort: "order",
                    expand: defaultExpand,
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                    requestKey: "loadTasks",
                }),
                app.pb.collection("milestones").getFullList({
                    sort: "order",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                    requestKey: "loadMilestones",
                }),
                app.store.activeProjectLabels,
                app.pb.collection("users").getFullList({ sort: "username", requestKey: "taskUsers" }),
            ]);
            data.tasks = tasks;
            data.milestones = milestones;
            data.labels = labels;
            data.users = users;
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err, false);
                data.isLoading = false;
            }
        }
    }

    const refresh = () => load();
    const onRealtimeTask = (e) => {
        const rec = e.detail?.record;
        if (!rec || rec.project != app.store.activeProject?.id) return;
        if (e.detail.action == "delete") {
            app.utils.removeByKey(data.tasks, "id", rec.id);
        } else {
            app.utils.pushOrReplaceObject(data.tasks, rec);
        }
    };
    const onRealtimeMilestone = (e) => {
        const rec = e.detail?.record;
        if (!rec || rec.project != app.store.activeProject?.id) return;
        if (e.detail.action == "delete") {
            app.utils.removeByKey(data.milestones, "id", rec.id);
        } else {
            app.utils.pushOrReplaceObject(data.milestones, rec);
        }
    };
    document.addEventListener("tasks:refresh", refresh);
    document.addEventListener("realtime:tasks", onRealtimeTask);
    document.addEventListener("realtime:milestones", onRealtimeMilestone);

    const watchers = [
        watch(() => route.query.view?.[0], (view) => {
            if (["board", "list", "milestones"].includes(view)) data.view = view;
        }),
    ];

    function setView(view) {
        data.view = view;
        app.utils.replaceQueryParams({ view: view == "board" ? undefined : view });
    }

    async function moveTaskToStatus(taskId, status, targetTaskId = "") {
        const task = data.tasks.find((t) => t.id == taskId);
        if (!task) return;

        const targetList = (data.tasksByStatus[status] || []).filter((t) => t.id != taskId);
        let newOrder = targetList.length;
        if (targetTaskId && targetTaskId != taskId) {
            const idx = targetList.findIndex((t) => t.id == targetTaskId);
            if (idx >= 0) {
                newOrder = idx;
            }
        }

        if (task.status == status && task.order == newOrder) return;

        const oldStatus = task.status;
        const oldOrder = task.order;
        task.status = status;
        task.order = newOrder;

        try {
            const saved = await app.pb.collection("tasks").update(task.id, { status, order: newOrder });
            Object.assign(task, saved);

            // normalize sibling orders inside target column
            targetList.splice(newOrder, 0, task);
            await Promise.all(targetList.map((item, idx) => {
                if (item.id == task.id || item.order == idx) return null;
                item.order = idx;
                return app.pb.collection("tasks").update(item.id, { order: idx }).catch(() => {});
            }));
        } catch (err) {
            task.status = oldStatus;
            task.order = oldOrder;
            if (!err?.isAbort) app.checkApiError(err);
        }
    }

    return t.div(
        {
            className: "app-body tasks-page",
            onunmount: () => {
                document.removeEventListener("tasks:refresh", refresh);
                document.removeEventListener("realtime:tasks", onRealtimeTask);
                document.removeEventListener("realtime:milestones", onRealtimeMilestone);
                watchers.forEach((w) => w.unwatch());
            },
        },
        app.components.activeProjectHeader(),
        t.div(
            { className: "page" },
            t.div(
                { className: "tasks-toolbar" },
                t.div(
                    { className: "tasks-view-switcher" },
                    [
                        { value: "board", icon: "ri-kanban-view-2", label: "Board" },
                        { value: "list", icon: "ri-list-check-2", label: "List" },
                        { value: "milestones", icon: "ri-flag-line", label: "Milestones" },
                    ].map((v) => t.button({
                        type: "button",
                        className: () => `header-btn ${data.view == v.value ? "active" : "secondary"}`,
                        onclick: () => setView(v.value),
                    }, t.i({ className: v.icon, ariaHidden: true }), t.span({ textContent: v.label }))),
                ),
                t.div({ className: "flex-fill" }),
                () => app.store.hasMaintainerAuth && t.button(
                    {
                        type: "button",
                        className: "btn sm secondary",
                        onclick: () => app.modals.openMilestoneUpsert(null, { onsave: load, ondelete: load }),
                    },
                    t.i({ className: "ri-flag-2-line", ariaHidden: true }),
                    t.span({ textContent: "New milestone" }),
                ),
                () => app.store.user?.id && t.button(
                    {
                        type: "button",
                        className: "btn sm",
                        onclick: () => app.modals.openTaskUpsert(null, { onsave: load, ondelete: load }),
                    },
                    t.i({ className: "ri-add-line", ariaHidden: true }),
                    t.span({ textContent: "New task / ticket" }),
                ),
            ),
            () => {
                if (data.isLoading) {
                    return t.div({ className: "txt-center p-20" }, t.span({ className: "loader lg" }));
                }
                if (data.view == "list") return listView();
                if (data.view == "milestones") return milestonesView();
                return boardView();
            },
        ),
    );

    function boardView() {
        return t.div(
            { className: "kanban-board" },
            kanbanColumns.map((col) => t.div(
                {
                    className: "kanban-column",
                    ondragover: (e) => {
                        if (data.draggedTaskId) e.preventDefault();
                        e.currentTarget.classList.add("drag-over");
                    },
                    ondragleave: (e) => {
                        if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.classList.remove("drag-over");
                    },
                    ondrop: (e) => {
                        e.preventDefault();
                        e.currentTarget.classList.remove("drag-over");
                        const taskId = e.dataTransfer.getData("text/plain") || data.draggedTaskId;
                        const targetCard = e.target.closest(".kanban-task-wrapper");
                        const targetId = targetCard?.dataset?.taskId || "";
                        data.draggedTaskId = "";
                        if (taskId) moveTaskToStatus(taskId, col.value, targetId);
                    },
                },
                t.header(
                    { className: "kanban-column-header" },
                    t.span({ className: `status-dot status-${col.value}` }),
                    t.span({ className: "txt", textContent: col.label }),
                    t.span({ className: "count", textContent: () => (data.tasksByStatus[col.value] || []).length }),
                    t.div({ className: "flex-fill" }),
                    () => app.store.user?.id && t.button({
                        type: "button",
                        className: "btn circle sm secondary transparent",
                        title: "Add task to " + col.label,
                        onclick: () => app.modals.openTaskUpsert({ status: col.value }, { onsave: load, ondelete: load }),
                    }, t.i({ className: "ri-add-line", ariaHidden: true })),
                ),
                t.div(
                    { className: "kanban-column-body" },
                    () => {
                        const tasks = data.tasksByStatus[col.value] || [];
                        if (!tasks.length) return t.div({ className: "kanban-empty" }, "Drop tasks here");
                        return tasks.map((task) => t.div(
                            {
                                className: "kanban-task-wrapper",
                                "html-data-task-id": task.id,
                                draggable: app.store.hasMaintainerAuth,
                                ondragstart: (e) => {
                                    data.draggedTaskId = task.id;
                                    e.dataTransfer.setData("text/plain", task.id);
                                    e.dataTransfer.effectAllowed = "move";
                                },
                                ondragend: () => data.draggedTaskId = "",
                            },
                            taskCard(task),
                        ));
                    },
                ),
            )),
        );
    }

    function listView() {
        return t.div(
            { className: "tasks-list-view" },
            t.div(
                { className: "tasks-filters" },
                t.div(
                    { className: "field tasks-search" },
                    t.input({
                        type: "search",
                        placeholder: "Search tasks and tickets...",
                        value: () => data.filter.search,
                        oninput: (e) => data.filter.search = e.target.value,
                    }),
                ),
                app.components.select({
                    options: [{ value: "", label: "All types" }, ...taskTypeOptions],
                    value: () => data.filter.type,
                    placeholder: "All types",
                    onchange: (opts) => data.filter.type = opts[0]?.value || "",
                }),
                app.components.select({
                    options: [{ value: "", label: "All priorities" }, ...taskPriorityOptions],
                    value: () => data.filter.priority,
                    placeholder: "All priorities",
                    onchange: (opts) => data.filter.priority = opts[0]?.value || "",
                }),
                app.components.select({
                    options: () => [{ value: "", label: "All milestones" }, ...data.milestones.map((m) => ({ value: m.id, label: m.title }))],
                    value: () => data.filter.milestone,
                    placeholder: "All milestones",
                    onchange: (opts) => data.filter.milestone = opts[0]?.value || "",
                }),
                app.components.select({
                    options: () => [{ value: "", label: "All assignees" }, ...data.users.map((u) => ({ value: u.id, label: u.username || u.email }))],
                    value: () => data.filter.assignee,
                    placeholder: "All assignees",
                    onchange: (opts) => data.filter.assignee = opts[0]?.value || "",
                }),
            ),
            () => {
                const tasks = data.filteredTasks;
                if (!tasks.length) return t.div({ className: "placeholder-card full-width" }, "No tasks found.");

                return t.div(
                    { className: "table-wrapper" },
                    t.table(
                        { className: "table tasks-table" },
                        t.thead(
                            null,
                            t.tr(
                                null,
                                t.th(null, "ID"),
                                t.th(null, "Title"),
                                t.th(null, "Type"),
                                t.th(null, "Status"),
                                t.th(null, "Priority"),
                                t.th(null, "Milestone"),
                                t.th(null, "Assignee"),
                            ),
                        ),
                        t.tbody(
                            null,
                            () => tasks.map((task) => t.tr(
                                {
                                    onclick: () => app.modals.openTaskUpsert(task, { onsave: load, ondelete: load }),
                                    style: "cursor:pointer",
                                },
                                t.td(null, t.span({ className: "task-number", textContent: "#" + app.utils.partialId(task.id, "-") })),
                                t.td(null, t.span({ textContent: task.title })),
                                t.td(null, t.span({ className: "task-type-badge", textContent: task.type })),
                                t.td(null, t.span({ className: "task-status-badge", textContent: task.status.replace("_", " ") })),
                                t.td(null, t.span({ className: `task-priority priority-${task.priority}`, textContent: task.priority })),
                                t.td(null, () => task.expand?.milestone?.title || "—"),
                                t.td(null, () => task.expand?.assignee?.username || "—"),
                            )),
                        ),
                    ),
                );
            },
        );
    }

    function milestonesView() {
        return t.div(
            { className: "milestones-view" },
            () => data.milestones.map((m) => {
                const related = data.tasks.filter((task) => task.milestone == m.id);
                const done = related.filter((task) => task.status == "done").length;
                const percent = related.length ? Math.round((done / related.length) * 100) : 0;

                return t.div(
                    { className: "milestone-card" },
                    t.div(
                        { className: "milestone-card-header" },
                        t.i({ className: "ri-flag-2-line", ariaHidden: true }),
                        t.strong({ textContent: m.title }),
                        t.span({ className: "txt-sm txt-hint", textContent: m.status }),
                        t.div({ className: "flex-fill" }),
                        () => app.store.hasMaintainerAuth && t.button({
                            type: "button",
                            className: "btn circle sm secondary transparent",
                            onclick: () => app.modals.openMilestoneUpsert(m, { onsave: load, ondelete: load }),
                        }, t.i({ className: "ri-pencil-line", ariaHidden: true })),
                    ),
                    t.div(
                        { className: "milestone-progress" },
                        t.div({ className: "milestone-progress-bar", style: () => `width:${percent}%` }),
                        t.span({ textContent: `${done}/${related.length} tasks (${percent}%)` }),
                    ),
                    t.div(
                        { className: "milestone-tasks" },
                        related.slice(0, 8).map((task) => t.div(
                            {
                                className: "milestone-task",
                                style: "cursor:pointer",
                                onclick: () => app.modals.openTaskUpsert(task, { onsave: load, ondelete: load }),
                            },
                            t.i({ className: task.status == "done" ? "ri-checkbox-circle-fill" : "ri-checkbox-blank-circle-line", ariaHidden: true }),
                            t.span({ textContent: task.title }),
                        )),
                    ),
                );
            }),
            () => !data.milestones.length && t.div({ className: "placeholder-card full-width" }, "No milestones yet."),
        );
    }
}
