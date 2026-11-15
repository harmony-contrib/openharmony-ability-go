(function (back) {
  // Focus navigation scopes keep a shadow tree's positive tabindex values
  // inside its host's position, rather than sorting the whole composed tree.
  const visible = (el) =>
    el.getClientRects().length !== 0 &&
    el.ownerDocument.defaultView.getComputedStyle(el).visibility === "visible";
  const eligible = (el) => !el.matches(":disabled") && !el.closest("[inert]") && visible(el);
  function scope(root) {
    const entries = [];
    function walk(el) {
      if (el.nodeType !== 1 || el.hasAttribute("inert")) return;
      const explicit = el.hasAttribute("tabindex");
      // A top-level editing host is sequentially focusable even though its
      // reflected tabIndex is -1. Nested editable elements need explicit tabs.
      const index =
        !explicit && el.isContentEditable && !el.parentElement?.isContentEditable ? 0 : el.tabIndex;
      if (el.shadowRoot || el.localName === "slot") {
        if (explicit && index < 0) return;
        let children;
        if (el.shadowRoot) children = scope(el.shadowRoot);
        else {
          const assigned = el.assignedElements({ flatten: true });
          children = scope(assigned.length ? assigned : el.children);
        }
        const self = index >= 0 && eligible(el) && !el.shadowRoot?.delegatesFocus ? [el] : [];
        entries.push({ index: Math.max(0, index), nodes: self.concat(children) });
        return;
      }
      if (el.localName === "iframe" || el.localName === "frame") {
        if (index < 0 || !eligible(el)) return;
        let children = [];
        try {
          if (el.contentDocument) children = scope(el.contentDocument);
        } catch (_) {
          /* A cross-origin browsing context is an opaque focus boundary. */
        }
        entries.push({ index, nodes: children.length ? children : [el] });
        return;
      }
      if (index >= 0 && eligible(el)) entries.push({ index, nodes: [el] });
      for (const child of el.children) walk(child);
    }
    for (const child of root.children || root) walk(child);
    entries.sort((a, b) => (a.index > 0 ? a.index : Infinity) - (b.index > 0 ? b.index : Infinity));
    return entries.flatMap((entry) => entry.nodes);
  }
  const candidates = scope(document);
  const radios = candidates.filter(
    (el) => el.localName === "input" && el.type === "radio" && el.name,
  );
  const ordered = candidates.filter((el) => {
    if (!radios.includes(el)) return true;
    const group = radios.filter(
      (r) => r.name === el.name && r.form === el.form && r.getRootNode() === el.getRootNode(),
    );
    const selected = group.find((r) => r.checked) || (back ? group[group.length - 1] : group[0]);
    return el === selected;
  });
  if (back) ordered.reverse();
  for (const el of ordered) {
    // A focus handler may remove a later candidate. Never stop at a failed focus.
    if (!el.isConnected || !eligible(el)) continue;
    const doc = el.ownerDocument;
    const before = doc.activeElement;
    el.focus();
    // Native keyboard focus resets the caret. For nested editing hosts that
    // also focuses their root editor, unlike plain HTMLElement.focus().
    if (el.isContentEditable && el.getRootNode().activeElement === el) {
      doc.getSelection()?.collapse(el, 0);
    }
    if (el.getRootNode().activeElement === el) return true;
    // Respect a page's focus handler that redirects to another control.
    if (
      doc.activeElement !== before &&
      doc.activeElement !== doc.body &&
      doc.activeElement !== doc.documentElement
    )
      return true;
  }
  return false;
});
