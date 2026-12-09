import { triggerDefinitionForType } from "../workflows/workflowNodeModal";

export function pageReviewView(route) {
    const reviewId = route.params.reviewId;

    const data = store({
        isLoading: true,
        isMerging: false,
        isPostingComment: false,
        review: {},
        diff: [],
        comments: [],
        newComment: "",
        showLogs: false,
        get canMerge() {
            return app.store.hasMaintainerAuth && data.review?.status === "open";
        },
    });

    load();

    async function load() {
        data.isLoading = true;
        try {
            const [review, comments, diff] = await Promise.all([
                app.pb.collection("reviews").getOne(reviewId, {
                    expand: "repository,author,linkedTask,mergedBy",
                    requestKey: "loadReview:" + reviewId,
                }),
                app.pb.collection("reviewComments").getFullList({
                    sort: "created",
                    filter: app.pb.filter("review={:id}", { id: reviewId }),
                    expand: "author",
                    requestKey: "loadReviewComments:" + reviewId,
                }),
                fetchDiff(),
            ]);
            data.review = review;
            data.comments = comments;
            data.diff = diff;
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err);
                data.isLoading = false;
            }
        }
    }

    async function fetchDiff() {
        try {
            const res = await app.pb.send("/api/reviews/" + encodeURIComponent(reviewId) + "/diff", { method: "GET" });
            return Array.isArray(res) ? res : [];
        } catch (err) {
            if (!err?.isAbort) console.warn("failed to load diff:", err);
            return [];
        }
    }

    async function merge() {
        if (!data.canMerge || data.isMerging) return;
        data.isMerging = true;
        try {
            const res = await app.pb.send("/api/reviews/" + encodeURIComponent(reviewId) + "/merge", { method: "POST" });
            data.review = res.execution || res;
            await load();
            app.toasts.success("Review merged");
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        } finally {
            data.isMerging = false;
        }
    }

    async function postComment() {
        const text = (data.newComment || "").trim();
        if (!text || data.isPostingComment) return;
        data.isPostingComment = true;
        try {
            const created = await app.pb.collection("reviewComments").create({
                review: reviewId,
                author: app.store.user.id,
                content: text,
            }, { expand: "author" });
            data.comments.push(created);
            data.newComment = "";
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        } finally {
            data.isPostingComment = false;
        }
    }

    return t.div(
        { className: "app-body review-view-page" },
        app.components.activeProjectHeader(),
        t.div(
            { className: "page review-view" },
            () => {
                if (data.isLoading) return t.div({ className: "txt-center p-20" }, t.span({ className: "loader lg" }));

                return t.div(
                    { className: "review-view-wrapper" },
                    // header
                    t.div(
                        { className: "review-view-header" },
                        t.div(
                            { className: "review-view-title-row" },
                            t.span({ className: `review-status status-${data.review?.status}` }, data.review?.status || ""),
                            t.span({ className: "review-number", textContent: "#" + app.utils.partialId(data.review?.id, "-") }),
                            t.h3({ className: "review-title" }, data.review?.title || ""),
                        ),
                        t.div(
                            { className: "review-view-meta txt-sm txt-hint" },
                            t.span(null, "Source: ", t.code(null, data.review?.sourceBranch || "")),
                            t.span(null, " → "),
                            t.span(null, "Target: ", t.code(null, data.review?.targetBranch || "")),
                            t.span(null, " • Repo: "),
                            t.strong(null, data.review?.expand?.repository?.name || data.review?.repository || ""),
                            t.span(null, " • By "),
                            t.strong(null, data.review?.expand?.author?.username || data.review?.author || ""),
                            t.span(null, " • "),
                            t.span({ textContent: app.utils.sinceNow(data.review?.created || "") }),
                        ),
                        t.div(
                            { className: "review-view-actions" },
                            () => data.canMerge && t.button({
                                type: "button",
                                className: () => `btn ${data.isMerging ? "loading" : ""}`,
                                onclick: merge,
                            }, t.i({ className: "ri-git-merge-line", ariaHidden: true }), t.span({ textContent: "Merge" })),
                            t.button({
                                type: "button",
                                className: "btn secondary",
                                onclick: () => data.showLogs = !data.showLogs,
                            }, t.i({ className: "ri-file-list-3-line", ariaHidden: true }), t.span({ textContent: "Comments" })),
                        ),
                    ),
                    // description
                    () => data.review?.description && t.div(
                        { className: "review-description" },
                        app.components.markdownPreview({ content: data.review.description }),
                    ),
                    // diff
                    t.div(
                        { className: "review-diff" },
                        t.h4({ className: "section-title" }, "Changes"),
                        () => {
                            if (!data.diff?.length) {
                                return t.div({ className: "txt-hint p-15" }, "No changes or failed to load diff.");
                            }
                            return data.diff.map((file) => app.components.diffPreview({
                                path: file.path,
                                content: file.patch,
                            }));
                        },
                    ),
                    // comments
                    () => data.showLogs && t.div(
                        { className: "review-comments" },
                        t.div(
                            { className: "review-comments-header" },
                            t.strong({ textContent: "Comments" }),
                        ),
                        t.div(
                            { className: "review-comments-list" },
                            () => data.comments.map((comment) => t.div(
                                { className: "review-comment-item" },
                                t.div(
                                    { className: "review-comment-header" },
                                    app.components.userAvatar({ user: comment.expand?.author || {}, className: "xs" }),
                                    t.strong({ textContent: comment.expand?.author?.username || "User" }),
                                    t.span({ className: "txt-sm txt-hint", textContent: app.utils.sinceNow(comment.created) }),
                                ),
                                app.components.markdownPreview({ content: comment.content }),
                                () => comment.filePath && t.div(
                                    { className: "review-comment-location txt-sm txt-hint" },
                                    t.i({ className: "ri-file-text-line", ariaHidden: true }),
                                    t.span({ textContent: comment.filePath + (comment.line ? ":" + comment.line : "") }),
                                ),
                            )),
                            () => !data.comments.length && t.div({ className: "txt-hint p-10" }, "No comments yet."),
                        ),
                        () => app.store.user?.id && t.div(
                            { className: "review-comment-composer" },
                            t.div(
                                { className: "field" },
                                t.textarea({
                                    rows: 2,
                                    placeholder: "Write a comment...",
                                    value: () => data.newComment,
                                    oninput: (e) => data.newComment = e.target.value,
                                }),
                            ),
                            t.button({
                                type: "button",
                                className: () => `btn sm secondary m-t-10 ${data.isPostingComment ? "loading" : ""}`,
                                disabled: () => data.isPostingComment || !data.newComment.trim(),
                                onclick: postComment,
                            }, t.i({ className: "ri-chat-3-line", ariaHidden: true }), t.span({ textContent: "Add comment" })),
                        ),
                    ),
                    // merge commit info
                    () => data.review?.status === "merged" && t.div(
                        { className: "review-merge-info m-t-20 p-15" },
                        t.strong({ textContent: "Merged by " }),
                        t.span({ textContent: data.review?.expand?.mergedBy?.username || "User" }),
                        t.span({ textContent: " at " }),
                        t.span({ textContent: app.utils.sinceNow(data.review?.mergedAt || "") }),
                        t.div({ className: "txt-sm txt-hint m-t-5" }, "Merge commit: ", t.code(null, data.review?.mergeCommit || "")),
                    ),
                );
            },
        ),
    );
}