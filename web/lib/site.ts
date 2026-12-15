export const REPO = "https://github.com/stele-land/stele";
// The deployed realm path. It is part of every signed message, so the verify
// command and the gnoweb links must both come from it.
export const REALM_PATH = "gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v2";
export const REALM_SHORT = REALM_PATH.replace(/\/r\/(g1\w{4})\w+(\w{3})\//, "/r/$1…$2/");
export const GNOWEB = `https://onyx.testnets.gno.land${REALM_PATH.slice("gno.land".length)}`;
export const EXAMPLE_CAPTURE = 42;

export function verifyCommand(capture: number = EXAMPLE_CAPTURE): string {
  return `python3 docs/verify.py --realm ${REALM_PATH} --capture ${capture}`;
}

export function gnoweb(path = ""): string {
  return path ? `${GNOWEB}:${path}` : GNOWEB;
}

export const PARAMS = {
  quorum: 3,
  witnesses: 5,
  capturePrice: 0.25,
  bond: 100,
  windowMinutes: 5,
  exitDelayHours: 24,
  minEveryMinutes: 60,
};
