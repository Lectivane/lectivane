// The service directory is shared by the connection tabs. Other help is
// attached by Go to the authorized form, including both torrent clients.
export let serviceDirectory;

export function setConnectionGuides(data) {
  serviceDirectory = data?.directory;
}
