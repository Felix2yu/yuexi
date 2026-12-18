/* 月汐统一确认框：无构建 vanilla JS，随 Go embed 发布。
 * 契约：role=alertdialog、aria-modal、Esc/遮罩取消、Tab 焦点陷阱、
 * body 滚动锁、危险操作初始焦点在取消、关闭后焦点归还 opener。
 */
(function () {
  'use strict';

  var DEFAULT_TITLE = '请确认';
  var DEFAULT_CANCEL_TEXT = '取消';
  var DEFAULT_CONFIRM_TEXT = '确认';
  var active = null;

  function injectStyles() {
    if (document.getElementById('yuexi-confirm-styles')) return;
    var style = document.createElement('style');
    style.id = 'yuexi-confirm-styles';
    style.textContent = [
      '.yx-confirm-host{position:fixed;inset:0;z-index:100}',
      '.yx-confirm-overlay{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;padding:1rem;background:rgba(76,29,73,.34);backdrop-filter:blur(6px);-webkit-backdrop-filter:blur(6px);animation:yxConfirmFade .16s ease-out}',
      '.yx-confirm-dialog{width:100%;max-width:26rem;border-radius:1.5rem;padding:1.35rem;background:rgba(255,255,255,.94);border:1px solid rgba(255,255,255,.75);box-shadow:0 24px 70px -18px rgba(190,24,93,.38);animation:yxConfirmPop .18s cubic-bezier(.22,1,.36,1)}',
      '.dark .yx-confirm-dialog{background:rgba(38,31,55,.97);border-color:rgba(255,255,255,.1);box-shadow:0 24px 70px -18px rgba(0,0,0,.72)}',
      '.yx-confirm-title{margin:0 0 .55rem;font-size:1.05rem;line-height:1.5;font-weight:700;color:#1f2937}',
      '.dark .yx-confirm-title{color:#f9fafb}',
      '.yx-confirm-message{margin:0;font-size:.875rem;line-height:1.75;color:#6b7280;white-space:pre-line}',
      '.dark .yx-confirm-message{color:#c7c2d4}',
      '.yx-confirm-actions{display:flex;justify-content:flex-end;gap:.65rem;margin-top:1.35rem}',
      '.yx-confirm-btn{appearance:none;border:1px solid transparent;border-radius:.9rem;padding:.62rem 1.05rem;font-size:.875rem;font-weight:600;line-height:1;cursor:pointer;transition:transform .16s ease,box-shadow .16s ease,background .16s ease}',
      '.yx-confirm-btn:focus-visible{outline:2px solid rgba(236,72,153,.72);outline-offset:2px}',
      '.yx-confirm-cancel{background:rgba(243,244,246,.95);color:#374151;border-color:rgba(229,231,235,.9)}',
      '.yx-confirm-cancel:hover{background:#f3f4f6;transform:translateY(-1px)}',
      '.dark .yx-confirm-cancel{background:rgba(255,255,255,.08);color:#e5e7eb;border-color:rgba(255,255,255,.1)}',
      '.dark .yx-confirm-cancel:hover{background:rgba(255,255,255,.13)}',
      '.yx-confirm-ok{color:#fff;background:linear-gradient(135deg,#ec4899 0%,#db2777 100%);box-shadow:0 10px 24px -10px rgba(219,39,119,.65)}',
      '.yx-confirm-ok:hover{transform:translateY(-1px);box-shadow:0 14px 30px -10px rgba(219,39,119,.72)}',
      '.yx-confirm-ok.is-normal{background:linear-gradient(135deg,#ec4899 0%,#a855f7 100%);box-shadow:0 10px 24px -10px rgba(168,85,247,.58)}',
      '@keyframes yxConfirmFade{from{opacity:0}to{opacity:1}}',
      '@keyframes yxConfirmPop{from{opacity:0;transform:translateY(10px) scale(.97)}to{opacity:1;transform:translateY(0) scale(1)}}',
      '@media (max-width:640px){.yx-confirm-dialog{border-radius:1.25rem;padding:1.15rem}.yx-confirm-actions{display:grid;grid-template-columns:1fr 1fr}.yx-confirm-btn{padding:.72rem .8rem}}'
    ].join('\n');
    document.head.appendChild(style);
  }

  function isHTMLElement(value) {
    return value instanceof HTMLElement;
  }

  function finish(state, result) {
    if (!state) return;
    document.removeEventListener('keydown', state.onKeydown, true);
    state.host.remove();
    document.body.style.overflow = state.previousOverflow;
    var trigger = state.trigger;
    if (trigger && trigger !== document.body && trigger.isConnected && trigger.focus) {
      queueMicrotask(function () { trigger.focus(); });
    }
    active = null;
    state.resolve(result);
  }

  window.confirmDialog = function (input, extraOptions) {
    var options = typeof input === 'string'
      ? Object.assign({ message: input }, extraOptions || {})
      : Object.assign({}, input);
    if (active) finish(active, false);

    injectStyles();
    var trigger = document.activeElement && isHTMLElement(document.activeElement)
      ? document.activeElement
      : null;
    var previousOverflow = document.body.style.overflow;

    var host = document.createElement('div');
    host.className = 'yx-confirm-host';
    var overlay = document.createElement('div');
    overlay.className = 'yx-confirm-overlay';
    overlay.setAttribute('data-confirm-overlay', '');

    var dialog = document.createElement('div');
    dialog.className = 'yx-confirm-dialog';
    dialog.setAttribute('role', 'alertdialog');
    dialog.setAttribute('aria-modal', 'true');
    dialog.setAttribute('aria-labelledby', 'yx-confirm-title');
    dialog.setAttribute('aria-describedby', 'yx-confirm-message');
    dialog.tabIndex = -1;

    var title = document.createElement('h2');
    title.className = 'yx-confirm-title';
    title.id = 'yx-confirm-title';
    title.textContent = options.title || DEFAULT_TITLE;

    var message = document.createElement('p');
    message.className = 'yx-confirm-message';
    message.id = 'yx-confirm-message';
    message.textContent = options.message || '';

    var actions = document.createElement('div');
    actions.className = 'yx-confirm-actions';

    var cancelButton = document.createElement('button');
    cancelButton.type = 'button';
    cancelButton.className = 'yx-confirm-btn yx-confirm-cancel';
    cancelButton.setAttribute('data-confirm-cancel', '');
    cancelButton.textContent = options.cancelText || DEFAULT_CANCEL_TEXT;

    var okButton = document.createElement('button');
    okButton.type = 'button';
    okButton.className = 'yx-confirm-btn yx-confirm-ok' + (options.danger ? '' : ' is-normal');
    okButton.setAttribute('data-confirm-ok', '');
    okButton.textContent = options.confirmText || DEFAULT_CONFIRM_TEXT;

    actions.appendChild(cancelButton);
    actions.appendChild(okButton);
    dialog.appendChild(title);
    dialog.appendChild(message);
    dialog.appendChild(actions);
    overlay.appendChild(dialog);
    host.appendChild(overlay);
    document.body.appendChild(host);

    return new Promise(function (resolve) {
      var state = {
        host: host,
        overlay: overlay,
        dialog: dialog,
        cancelButton: cancelButton,
        okButton: okButton,
        trigger: trigger,
        previousOverflow: previousOverflow,
        resolve: resolve,
        onKeydown: null
      };

      function cancel() { if (active === state) finish(state, false); }
      function confirm() { if (active === state) finish(state, true); }

      state.onKeydown = function (event) {
        if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          cancel();
          return;
        }
        if (event.key !== 'Tab') return;

        var first = cancelButton;
        var last = okButton;
        var current = document.activeElement;
        if (event.shiftKey && (current === first || !dialog.contains(current))) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && current === last) {
          event.preventDefault();
          first.focus();
        }
      };

      overlay.addEventListener('mousedown', function (event) {
        if (event.target !== overlay) return;
        event.preventDefault();
        cancel();
      });
      cancelButton.addEventListener('click', cancel);
      okButton.addEventListener('click', confirm);
      document.addEventListener('keydown', state.onKeydown, true);
      document.body.style.overflow = 'hidden';
      active = state;

      requestAnimationFrame(function () {
        (options.danger === false ? okButton : cancelButton).focus();
      });
    });
  };
})();
