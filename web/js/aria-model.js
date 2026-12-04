// aria-model.js — pure ARIA role/attribute model. No DOM access, so it can
// be unit-tested in Node and reused by the checker in the browser.
(function (global) {
  "use strict";

  // Global aria-* attributes valid on every role.
  const GLOBAL_ATTRS = new Set([
    "aria-atomic", "aria-busy", "aria-controls", "aria-current",
    "aria-describedby", "aria-description", "aria-details", "aria-disabled",
    "aria-dropeffect", "aria-errormessage", "aria-flowto", "aria-grabbed",
    "aria-haspopup", "aria-hidden", "aria-invalid", "aria-keyshortcuts",
    "aria-label", "aria-labelledby", "aria-live", "aria-owns",
    "aria-relevant", "aria-roledescription",
  ]);

  // Role-specific supported attributes (in addition to the global ones).
  const ROLE_ATTRS = {
    button: ["aria-expanded", "aria-pressed"],
    checkbox: ["aria-checked", "aria-readonly", "aria-required"],
    combobox: ["aria-activedescendant", "aria-autocomplete", "aria-expanded",
      "aria-readonly", "aria-required"],
    dialog: ["aria-modal"],
    grid: ["aria-activedescendant", "aria-colcount", "aria-level",
      "aria-multiselectable", "aria-readonly", "aria-rowcount"],
    gridcell: ["aria-colindex", "aria-colspan", "aria-readonly",
      "aria-required", "aria-rowindex", "aria-rowspan", "aria-selected"],
    heading: ["aria-level"],
    link: ["aria-expanded"],
    listbox: ["aria-activedescendant", "aria-multiselectable",
      "aria-readonly", "aria-required"],
    menuitemcheckbox: ["aria-checked"],
    menuitemradio: ["aria-checked", "aria-posinset", "aria-setsize"],
    option: ["aria-checked", "aria-posinset", "aria-selected", "aria-setsize"],
    progressbar: ["aria-valuemax", "aria-valuemin", "aria-valuenow",
      "aria-valuetext"],
    radio: ["aria-checked", "aria-posinset", "aria-setsize"],
    radiogroup: ["aria-readonly", "aria-required"],
    row: ["aria-colindex", "aria-expanded", "aria-level", "aria-rowindex",
      "aria-selected"],
    scrollbar: ["aria-controls", "aria-orientation", "aria-valuemax",
      "aria-valuemin", "aria-valuenow", "aria-valuetext"],
    searchbox: ["aria-activedescendant", "aria-autocomplete",
      "aria-multiline", "aria-placeholder", "aria-readonly", "aria-required"],
    separator: ["aria-orientation", "aria-valuemax", "aria-valuemin",
      "aria-valuenow", "aria-valuetext"],
    slider: ["aria-orientation", "aria-readonly", "aria-valuemax",
      "aria-valuemin", "aria-valuenow", "aria-valuetext"],
    spinbutton: ["aria-readonly", "aria-required", "aria-valuemax",
      "aria-valuemin", "aria-valuenow", "aria-valuetext"],
    switch: ["aria-checked", "aria-readonly", "aria-required"],
    tab: ["aria-posinset", "aria-selected", "aria-setsize"],
    tablist: ["aria-level", "aria-multiselectable", "aria-orientation"],
    tabpanel: ["aria-expanded"],
    textbox: ["aria-activedescendant", "aria-autocomplete", "aria-multiline",
      "aria-placeholder", "aria-readonly", "aria-required"],
    tree: ["aria-activedescendant", "aria-multiselectable",
      "aria-orientation", "aria-required"],
    treegrid: ["aria-activedescendant", "aria-colcount", "aria-expanded",
      "aria-level", "aria-multiselectable", "aria-readonly", "aria-required",
      "aria-rowcount"],
    treeitem: ["aria-checked", "aria-expanded", "aria-level", "aria-posinset",
      "aria-selected", "aria-setsize"],
  };

  // Roles that must be contained by one of these ancestor roles.
  const REQUIRED_CONTEXT = {
    cell: ["row"],
    columnheader: ["row"],
    gridcell: ["row"],
    listitem: ["list", "group"],
    menuitem: ["menu", "menubar", "group"],
    menuitemcheckbox: ["menu", "menubar", "group"],
    menuitemradio: ["menu", "menubar", "group"],
    option: ["listbox", "group", "tree"],
    row: ["table", "grid", "treegrid", "rowgroup"],
    rowgroup: ["table", "grid", "treegrid"],
    rowheader: ["row"],
    tab: ["tablist"],
    treeitem: ["tree", "group"],
  };

  // Roles that should own at least one of these descendant roles.
  const REQUIRED_OWNED = {
    list: ["listitem"],
    listbox: ["option"],
    menu: ["menuitem", "menuitemcheckbox", "menuitemradio"],
    menubar: ["menuitem", "menuitemcheckbox", "menuitemradio"],
    radiogroup: ["radio"],
    row: ["cell", "columnheader", "rowheader", "gridcell"],
    tablist: ["tab"],
    table: ["row", "rowgroup"],
    grid: ["row", "rowgroup"],
    tree: ["treeitem", "group"],
  };

  // Roles that must have an accessible name.
  const NAME_REQUIRED = new Set([
    "button", "checkbox", "combobox", "link", "menuitem",
    "menuitemcheckbox", "menuitemradio", "option", "radio", "searchbox",
    "slider", "spinbutton", "switch", "tab", "textbox", "treeitem", "img",
  ]);

  // Roles where aria-label / aria-labelledby are prohibited.
  const NAME_PROHIBITED = new Set([
    "caption", "code", "definition", "deletion", "emphasis", "generic",
    "insertion", "mark", "paragraph", "presentation", "none", "strong",
    "subscript", "superscript", "suggestion", "term", "time",
  ]);

  // Landmark roles used for duplicate-name grouping.
  const LANDMARKS = new Set([
    "banner", "complementary", "contentinfo", "form", "main", "navigation",
    "region", "search",
  ]);

  // Token / value constraints for well-known attributes.
  const ATTR_VALUES = {
    "aria-checked": ["true", "false", "mixed", "undefined"],
    "aria-current": ["page", "step", "location", "date", "time", "true", "false"],
    "aria-dropeffect": ["copy", "execute", "link", "move", "none", "popup"],
    "aria-expanded": ["true", "false", "undefined"],
    "aria-grabbed": ["true", "false", "undefined"],
    "aria-haspopup": ["false", "true", "menu", "listbox", "tree", "grid", "dialog"],
    "aria-hidden": ["true", "false", "undefined"],
    "aria-invalid": ["grammar", "false", "spelling", "true"],
    "aria-live": ["assertive", "off", "polite"],
    "aria-orientation": ["horizontal", "undefined", "vertical"],
    "aria-pressed": ["false", "mixed", "true", "undefined"],
    "aria-relevant": ["additions", "all", "removals", "text", "additions text"],
    "aria-selected": ["true", "false", "undefined"],
    "aria-sort": ["ascending", "descending", "none", "other"],
    "aria-autocomplete": ["both", "inline", "list", "none"],
    "aria-modal": ["true", "false"],
    "aria-multiline": ["true", "false"],
    "aria-multiselectable": ["true", "false"],
    "aria-readonly": ["true", "false"],
    "aria-required": ["true", "false"],
    "aria-busy": ["true", "false"],
    "aria-atomic": ["true", "false"],
    "aria-disabled": ["true", "false"],
  };

  const NUMERIC_ATTRS = new Set([
    "aria-colcount", "aria-colindex", "aria-colspan", "aria-level",
    "aria-posinset", "aria-rowcount", "aria-rowindex", "aria-rowspan",
    "aria-setsize", "aria-valuemax", "aria-valuemin", "aria-valuenow",
  ]);

  const IDREF_ATTRS = new Set([
    "aria-activedescendant", "aria-controls", "aria-details",
    "aria-errormessage", "aria-flowto", "aria-owns",
  ]);
  const IDREF_LIST_ATTRS = new Set(["aria-describedby", "aria-labelledby"]);

  // Implicit roles for common HTML elements.
  function implicitRole(tagName, typeAttr, hasHref) {
    const tag = (tagName || "").toLowerCase();
    const type = (typeAttr || "").toLowerCase();
    if (tag === "a" || tag === "area") return hasHref ? "link" : null;
    if (tag === "button") return "button";
    if (tag === "select") return "combobox";
    if (tag === "textarea") return "textbox";
    if (tag === "img") return "img";
    if (tag === "nav") return "navigation";
    if (tag === "main") return "main";
    if (tag === "aside") return "complementary";
    if (tag === "header") return "banner";
    if (tag === "footer") return "contentinfo";
    if (tag === "form") return "form";
    if (tag === "ul" || tag === "ol") return "list";
    if (tag === "li") return "listitem";
    if (tag === "table") return "table";
    if (tag === "tr") return "row";
    if (tag === "th") return "columnheader";
    if (tag === "td") return "cell";
    if (tag === "progress") return "progressbar";
    if (tag === "dialog") return "dialog";
    if (/^h[1-6]$/.test(tag)) return "heading";
    if (tag === "input") {
      if (type === "checkbox") return "checkbox";
      if (type === "radio") return "radio";
      if (type === "range") return "slider";
      if (type === "number") return "spinbutton";
      if (type === "button" || type === "submit" || type === "reset") return "button";
      if (type === "search") return "searchbox";
      if (type === "hidden") return null;
      return "textbox";
    }
    return null;
  }

  function isValidAttrForRole(role, attr) {
    if (!attr.startsWith("aria-")) return true;
    if (GLOBAL_ATTRS.has(attr)) return true;
    const supported = ROLE_ATTRS[role];
    return !!supported && supported.includes(attr);
  }

  // Returns an error string when the value is invalid, otherwise null.
  function validateAttrValue(attr, value) {
    if (ATTR_VALUES[attr]) {
      if (!ATTR_VALUES[attr].includes(value)) {
        return `invalid value "${value}" for ${attr}`;
      }
      return null;
    }
    if (NUMERIC_ATTRS.has(attr)) {
      if (value.trim() === "" || Number.isNaN(Number(value))) {
        return `${attr} expects a number, got "${value}"`;
      }
      return null;
    }
    return null;
  }

  const AriaModel = {
    GLOBAL_ATTRS, ROLE_ATTRS, REQUIRED_CONTEXT, REQUIRED_OWNED,
    NAME_REQUIRED, NAME_PROHIBITED, LANDMARKS, ATTR_VALUES,
    IDREF_ATTRS, IDREF_LIST_ATTRS,
    implicitRole, isValidAttrForRole, validateAttrValue,
    isNameRequired: (role) => NAME_REQUIRED.has(role),
    isNameProhibited: (role) => NAME_PROHIBITED.has(role),
    isLandmark: (role) => LANDMARKS.has(role),
    knownRole: (role) =>
      role in ROLE_ATTRS || NAME_REQUIRED.has(role) || NAME_PROHIBITED.has(role) ||
      LANDMARKS.has(role) || role in REQUIRED_CONTEXT || role in REQUIRED_OWNED ||
      ["alert", "alertdialog", "application", "article", "definition",
        "directory", "document", "feed", "figure", "group", "log", "marquee",
        "math", "note", "region", "status", "timer", "toolbar", "tooltip",
        "generic", "presentation", "none"].includes(role),
  };

  if (typeof module !== "undefined" && module.exports) {
    module.exports = AriaModel;
  } else {
    global.AriaModel = AriaModel;
  }
})(typeof window !== "undefined" ? window : globalThis);
