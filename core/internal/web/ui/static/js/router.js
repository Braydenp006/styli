// Routes live in the part of the address after "#", so the server needs no
// route table of its own:
//   #/                 all notes
//   #/folder/<path>    one folder
//   #/note/<id>        one note (add /page/<n> to open a notebook at that page)
//   #/note/<id>/pdf/<n>  an attached PDF of that note, drawn in Styli's own PDF view
//   #/note/<id>/history   its saved versions (add /<version> to open that one)
//   #/trash  #/nexus  #/conflicts  #/activity  #/dashboard  #/settings
//   #/nexus/path/<id>  the Nexus with one path selected (#/itinerarium/<id>, from before, opens it too)
//   #/settings/keys    the keyboard shortcuts; #/settings/pair starts pairing a device
//   #/audire           the recordings
//   #/join/<secret>    a one-time sign-in link (see views/signin.js)
export function parseRoute(hash) {
  const parts = hash.replace(/^#\/?/, "").split("/").filter(Boolean).map(decodeSafe);
  const [name, ...rest] = parts;
  switch (name) {
    case undefined:
      return { name: "home" };
    case "folder":
      return { name: "folder", path: rest.join("/") };
    case "note":
      if (rest.length === 1) return { name: "note", id: rest[0] };
      if (rest.length === 3 && rest[1] === "page" && /^[1-9]\d*$/.test(rest[2])) return { name: "note", id: rest[0], page: Number(rest[2]) };
      if (rest.length === 3 && rest[1] === "pdf" && /^\d+$/.test(rest[2])) return { name: "pdf", id: rest[0], file: Number(rest[2]) };
      if (rest.length === 2 && rest[1] === "history") return { name: "history", id: rest[0] };
      if (rest.length === 3 && rest[1] === "history") return { name: "history", id: rest[0], version: rest[2] };
      return { name: "notfound" };
    case "join":
      return { name: "join", token: rest.length === 1 ? rest[0] : "" };
    case "settings":
      if (rest.length === 0) return { name };
      return rest.length === 1 && (rest[0] === "keys" || rest[0] === "pair") ? { name, section: rest[0] } : { name: "notfound" };
    case "nexus":
      if (rest.length === 0) return { name };
      return rest.length === 2 && rest[0] === "path" ? { name, path: rest[1] } : { name: "notfound" };
    case "itinerarium": // the tab that paths had before they moved into the Nexus
      if (rest.length === 0) return { name: "nexus", paths: true };
      return rest.length === 1 ? { name: "nexus", path: rest[0] } : { name: "notfound" };
    case "audire":
    case "trash":
    case "conflicts":
    case "activity":
    case "dashboard":
      return rest.length === 0 ? { name } : { name: "notfound" };
    default:
      return { name: "notfound" };
  }
}

function decodeSafe(s) {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

export const href = {
  home: () => "#/",
  folder: (path) => "#/folder/" + path.split("/").map(encodeURIComponent).join("/"),
  note: (id, page) => "#/note/" + encodeURIComponent(id) + (page > 0 ? "/page/" + page : ""),
  pdf: (id, file) => "#/note/" + encodeURIComponent(id) + "/pdf/" + file,
  history: (id, version) => "#/note/" + encodeURIComponent(id) + "/history" + (version ? "/" + encodeURIComponent(version) : ""),
  trash: () => "#/trash",
  nexus: () => "#/nexus",
  nexusPath: (id) => "#/nexus/path/" + encodeURIComponent(id),
  audire: () => "#/audire",
  conflicts: () => "#/conflicts",
  activity: () => "#/activity",
  dashboard: () => "#/dashboard",
  settings: () => "#/settings",
  pairDevice: () => "#/settings/pair",
};

export function onRouteChange(fn) {
  const run = () => fn(parseRoute(location.hash));
  window.addEventListener("hashchange", run);
  run();
}
