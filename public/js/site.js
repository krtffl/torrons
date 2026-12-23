// Behaviour shared by every page. Everything works without it except voting,
// which needs htmx.
(function () {
    'use strict';

    // ---------- current section in the menus ----------

    // data-nav holds path prefixes; the longest one that matches wins, and "/"
    // only matches the home page.
    function matchLength(link, path) {
        return link.dataset.nav.split(' ').reduce(function (best, prefix) {
            var hit = prefix === '/' ? path === '/' : path.indexOf(prefix) === 0;
            return hit && prefix.length > best ? prefix.length : best;
        }, 0);
    }

    function markCurrent(nav) {
        var current = null;
        var length = 0;
        nav.querySelectorAll('[data-nav]').forEach(function (link) {
            var n = matchLength(link, location.pathname);
            if (n > length) { current = link; length = n; }
        });
        if (current) {
            current.setAttribute('aria-current', current.pathname === location.pathname ? 'page' : 'true');
        }
    }

    // ---------- duel ----------

    var MESSAGES = {
        failed: "No s'ha pogut desar. Torna-ho a provar.",
        saved: "La teva resposta s'ha desat, però no hem pogut carregar el duel següent. Recarrega la pàgina.",
        closed: 'Aquest duel ja està votat o tancat. Recarrega la pàgina.',
        tooFast: 'Vas molt de pressa. Espera un moment.'
    };

    function duelOf(event) {
        var source = event.detail.elt;
        return source && source.closest ? source.closest('.duel') : null;
    }

    function markPick(card) {
        var duel = card.closest('.duel');
        if (duel.dataset.busy) { return; }
        duel.dataset.busy = 'true';
        duel.querySelectorAll('[data-pick]').forEach(function (other) {
            other.classList.toggle('is-picked', other === card);
            other.classList.toggle('is-other', other !== card);
        });
        card.querySelector('[data-pick-label]').textContent = 'Triat';
    }

    function resetPick(duel) {
        delete duel.dataset.busy;
        duel.querySelectorAll('[data-pick]').forEach(function (card) {
            card.classList.remove('is-picked', 'is-other');
            card.querySelector('[data-pick-label]').textContent = 'Trio aquest';
        });
    }

    function failure(xhr) {
        if (xhr && xhr.getResponseHeader('X-Answer-Saved')) { return 'saved'; }
        if (xhr && xhr.status === 409) { return 'closed'; }
        return xhr && xhr.status === 429 ? 'tooFast' : 'failed';
    }

    function duelFailed(event) {
        var duel = duelOf(event);
        if (!duel) { return; }
        var reason = failure(event.detail.xhr);
        document.getElementById('duel-status').textContent = MESSAGES[reason];
        // Answering again can't work, or would count twice.
        if (reason === 'saved' || reason === 'closed') {
            duel.querySelectorAll('button').forEach(function (button) { button.disabled = true; });
            return;
        }
        resetPick(duel);
    }

    function initDuel(area) {
        area.addEventListener('click', function (event) {
            var card = event.target.closest('[data-pick]');
            if (card) { markPick(card); }
        });
        ['htmx:responseError', 'htmx:sendError', 'htmx:timeout'].forEach(function (name) {
            document.body.addEventListener(name, duelFailed);
        });
        // The pressed button is gone after the swap: keep keyboard users on
        // the duel without moving the page.
        document.body.addEventListener('htmx:afterSettle', function () {
            if (document.activeElement && document.activeElement !== document.body) { return; }
            var first = area.querySelector('[data-pick]');
            if (first) { first.focus({ preventScroll: true }); }
        });
    }

    // ---------- long rankings ----------

    // Every row is in the page, so readers without scripts and search engines
    // get them all.
    function initCollapse(table) {
        var rows = Array.prototype.slice.call(table.tBodies[0].rows, Number(table.dataset.collapse));
        if (rows.length < 3) { return; }
        rows.forEach(function (row) { row.hidden = true; });
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'button button--line rank-more';
        button.textContent = table.dataset.collapseText.replace('%d', rows.length);
        button.addEventListener('click', function () {
            rows.forEach(function (row) { row.hidden = false; });
            rows[0].querySelector('a').focus({ preventScroll: true });
            button.remove();
        });
        table.closest('.rank').insertAdjacentElement('afterend', button);
    }

    // ---------- type select ----------

    // Choosing with the mouse or a finger goes straight there. With the
    // keyboard, arrows only move through the list: Enter goes.
    function initTypeSelect(form) {
        var select = form.querySelector('select');
        var byKey = false;
        form.querySelector('button').hidden = true;
        select.addEventListener('keydown', function (event) {
            if (event.key === 'Enter') { event.preventDefault(); form.submit(); return; }
            byKey = event.key !== 'Tab';
        });
        select.addEventListener('pointerdown', function () { byKey = false; });
        select.addEventListener('change', function () {
            if (byKey) { form.querySelector('button').hidden = false; return; }
            form.submit();
        });
    }

    // ---------- share ----------

    function nativeShare(element) {
        navigator.share({ text: element.dataset.shareText, url: element.dataset.shareUrl }).catch(function () {});
    }

    // Buttons stay hidden where the browser can't do what they say.
    function showShareButtons() {
        if (navigator.share) {
            document.querySelectorAll('[data-share-native]').forEach(function (button) { button.hidden = false; });
        }
        if (navigator.clipboard) {
            document.querySelectorAll('[data-share-copy], [data-share-copy-from]').forEach(function (button) { button.hidden = false; });
        }
    }

    function copy(button) {
        var text = button.dataset.shareCopy || document.getElementById(button.dataset.shareCopyFrom).value;
        navigator.clipboard.writeText(text).then(function () {
            if (!button.dataset.label) { button.dataset.label = button.textContent; }
            button.textContent = button.dataset.shareDone;
            setTimeout(function () { button.textContent = button.dataset.label; }, 2000);
        }).catch(function () {});
    }

    // One listener for the page, so that it also serves the parts htmx brings
    // in later.
    function initShare() {
        showShareButtons();
        document.body.addEventListener('htmx:afterSettle', showShareButtons);
        document.body.addEventListener('click', function (event) {
            var button = event.target.closest('[data-share-copy], [data-share-copy-from]');
            if (button) { copy(button); return; }
            var share = navigator.share && event.target.closest('[data-share-native], [data-share-native-link]');
            if (share) { event.preventDefault(); nativeShare(share); }
        });
    }

    // ---------- embed code (press page) ----------

    function initEmbed(section) {
        var select = section.querySelector('[data-embed-class]');
        function update() {
            var frame = section.querySelector('iframe').cloneNode();
            frame.src = section.dataset.embed + '/embed/leaderboard?classId=' + encodeURIComponent(select.value);
            section.querySelector('iframe').replaceWith(frame);
            var code = frame.cloneNode();
            code.style.border = '0';
            code.title = 'Rànquing Torrorèndum';
            section.querySelector('[data-embed-code]').value = code.outerHTML;
        }
        select.addEventListener('change', update);
        update();
    }

    document.addEventListener('DOMContentLoaded', function () {
        document.querySelectorAll('.site-nav, .tab-bar').forEach(markCurrent);
        document.querySelectorAll('[data-duel-area]').forEach(initDuel);
        document.querySelectorAll('[data-collapse]').forEach(initCollapse);
        document.querySelectorAll('[data-type-select]').forEach(initTypeSelect);
        document.querySelectorAll('[data-embed]').forEach(initEmbed);
        initShare();
    });
})();
