import { triggerDefinitionForType } from "../workflows/workflowNodeModal";

const reviewStatusOptions = [
    { value: "open", label: "Open" },
    { value: "merged", label: "Merged" },
    { value: "closed", label: "Closed" },
];

export function pageReviews(route) {
    const projectName = route.params.projectName;

    const data = store({
        isLoading: true,
        reviews: [],
        filter: "open",
        selectedReviewId: null,
    });

    load();

    async function load() {
        data.isLoading = true;
        try {
            const reviews = await app.pb.collection("reviews").getFullList({
                sort: "-created",
                filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                expand: "repository,author,linkedTask,mergedBy",
                requestKey: "loadReviews",
            });
            data.reviews = reviews;
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err, false);
                data.isLoading = false;
            }
        }
    }

    function getFilteredReviews() {
        if (data.filter === "all") return data.reviews;
        return data.reviews.filter((r) => r.status === data.filter);
    }

    async function createReview() {
        try {
            const wf = await app.pb.collection("reviews").create({
                project: app.store.activeProject.id,
                name: "New Review",
                active: false,
                triggerType: "manual",
                nodes: [],
                edges: [],
            });
            navigation.navigate(app.store.activeProjectReviewsURL + "/" + wf.id);
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        }
    }

    async function openCreateModal() {
        app.modals.openReviewCreate();
    }

    return t.div(
        { className: "app-body reviews-page" },
        app.components.activeProjectHeader(),
        t.div(
            { className: "page" },
            t.div(
                { className: "reviews-toolbar" },
                t.h2({ className: "section-title" }, "Code Reviews"),
                t.div({ className: "flex-fill" }),
                t.div(
                    { className: "filters" },
                    reviewStatusOptions.map((opt) => t.button({
                        type: "button",
                        className: () => `btn sm ${data.filter === opt.value ? "primary" : "secondary outline"}`,
                        onclick: () => data.filter = opt.value,
                    }, t.span({ textContent: opt.label }))),
                ),
                t.button(
                    { type: "button", className: "btn sm", onclick: openCreateModal },
                    t.i({ className: "ri-add-line", ariaHidden: true }),
                    t.span({ textContent: "New review" }),
                ),
            ),
            () => {
                if (data.isLoading) return t.div({ className: "txt-center p-20" }, t.span({ className: "loader lg" }));

                const reviews = getFilteredReviews();
                if (!reviews.length) {
                    return t.div({ className: "placeholder-card full-width" },
                        t.div({ className: "icon" }, t.i({ className: "ri-git-merge-line", ariaHidden: true })),
                        t.div({ className: "content txt-center txt-hint" },
                            t.h6(null, "No reviews yet"),
                            t.p(null, "Create a new code review to get started."),
                        ),
                    );
                }

                return t.div(
                    { className: "reviews-list" },
                    reviews.map((review) => t.a(
                        {
                            rid: review.id + review.updated,
                            className: "review-card",
                            href: () => app.store.activeProjectReviewsURL + "/" + review.id,
                        },
                        t.div(
                            { className: "review-card-header" },
                            t.span({ className: `review-status status-${review.status}` }, review.status),
                            t.span({ className: "review-number", textContent: "#" + app.utils.partialId(review.id, "-") }),
                        ),
                        t.div(
                            { className: "review-card-body" },
                            t.div({ className: "review-title", textContent: review.title }),
                            t.div({ className: "review-meta txt-sm txt-hint" },
                                t.span(null, "Source: ", t.code(null, review.sourceBranch)),
                                t.span(null, " → "),
                                t.span(null, "Target: ", t.code(null, review.targetBranch)),
                                t.span(null, " • Repo: "),
                                t.strong(null, review.expand?.repository?.name || review.repository),
                            ),
                            t.div({ className: "review-meta txt-sm txt-hint" },
                                t.span(null, "By "),
                                t.strong(null, review.expand?.author?.username || review.author),
                                t.span(null, " • "),
                                t.span({ textContent: app.utils.sinceNow(review.created) }),
                            ),
                        ),
                        t.div(
                            { className: "review-card-actions" },
                            t.span({ className: "review-repo-icon" },
                                t.i({ className: "ri-git-repository-line", ariaHidden: true }),
                            ),
                        ),
                    )),
                );
            },
        ),
    );
}