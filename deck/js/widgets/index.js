// Every widget kind. Importing this registers them all.
import "./flight.js";
import "./ship.js";
import "./combat.js";
import "./industry.js";
import "./person.js";
import "./groups.js";
import "./chrome.js";
export { createModel, widgetKinds, widgetDef } from "./base.js";
export { lamp, LAMPS } from "./flight.js";
export { pickTab, TAB_OF, WORK_TABS } from "./industry.js";
export { OPS } from "./chrome.js";
