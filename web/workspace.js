(() => {
    "use strict";

    const body = document.body;

    if (!body.classList.contains("admin-shell") &&
        !body.classList.contains("login-shell")) {
        return;
    }

    const main = document.getElementById("main");

    if (!main) return;

    let pending = false;
    let skeletonTimer;
    let recoveryTimer;
    let activeButton = null;

    const status = document.createElement("div");
    status.className = "workspace-request-status";
    status.setAttribute("role", "status");
    status.setAttribute("aria-live", "polite");
    status.hidden = true;
    document.body.append(status);

    const skeleton = document.createElement("div");
    skeleton.className = "workspace-skeleton";
    skeleton.setAttribute("aria-hidden", "true");
    skeleton.hidden = true;

    for (const name of [
        "heading", "description", "metrics",
        "row", "row", "row", "row"
    ]) {
        const element = document.createElement("div");
        element.className = "skeleton-" + name;
        skeleton.append(element);
    }

    main.append(skeleton);

    function reset() {
        pending = false;

        clearTimeout(skeletonTimer);
        clearTimeout(recoveryTimer);

        body.classList.remove("request-pending");
        main.removeAttribute("aria-busy");

        skeleton.hidden = true;
        status.hidden = true;

        if (activeButton) {
            activeButton.removeAttribute("aria-disabled");
            activeButton.classList.remove("button-pending");
            activeButton = null;
        }
    }

    function begin(message, showSkeleton, button) {
        if (pending) return false;

        pending = true;
        body.classList.add("request-pending");
        main.setAttribute("aria-busy", "true");

        status.textContent = message;
        status.hidden = false;

        if (button) {
            activeButton = button;
            button.setAttribute("aria-disabled", "true");
            button.classList.add("button-pending");
        }

        if (showSkeleton) {
            skeletonTimer = setTimeout(() => {
                if (pending) skeleton.hidden = false;
            }, 150);
        }

        recoveryTimer = setTimeout(() => {
            reset();
            status.textContent =
                "The request is taking longer than expected. Check the page before retrying.";
            status.hidden = false;
        }, 30000);

        return true;
    }

    document.addEventListener("click", event => {
        if (event.defaultPrevented ||
            event.button !== 0 ||
            event.ctrlKey ||
            event.metaKey ||
            event.shiftKey ||
            event.altKey) {
            return;
        }

        const target = event.target;

        if (!(target instanceof Element)) return;

        const link = target.closest("a[href]");

        if (!link ||
            link.hasAttribute("download") ||
            (link.target && link.target !== "_self")) {
            return;
        }

        const url = new URL(link.href, location.href);

        if (url.origin !== location.origin ||
            !url.pathname.startsWith("/admin") ||
            (url.pathname === location.pathname &&
             url.search === location.search)) {
            return;
        }

        if (!begin("Loading workspace…", true, null)) {
            event.preventDefault();
        }
    });

    document.addEventListener("submit", event => {
        if (event.defaultPrevented) return;

        const form = event.target;

        if (!(form instanceof HTMLFormElement)) return;

        const url = new URL(form.action, location.href);

        if (url.origin !== location.origin ||
            !url.pathname.startsWith("/admin")) {
            return;
        }

        const button = event.submitter instanceof HTMLElement
            ? event.submitter
            : null;

        const message = url.pathname === "/admin/login"
            ? "Verifying credentials…"
            : "Processing request…";

        if (!begin(message, false, button)) {
            event.preventDefault();
        }
    });

    window.addEventListener("pageshow", reset);
})();
