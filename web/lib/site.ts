export const REPO = "https://github.com/stele-land/stele";
export const REALM_PATH = "gno.land/r/stele";
export const GNOWEB = "https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v2";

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
