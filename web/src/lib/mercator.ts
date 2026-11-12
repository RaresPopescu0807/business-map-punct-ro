// MapLibre's world size in pixels at zoom 0.
export const TILE_SIZE = 512;

// Web Mercator coordinates in [0, 1], y growing southwards, and back.
export const mercatorX = (lon: number) => (lon + 180) / 360;
export const mercatorY = (lat: number) =>
  (1 - Math.log(Math.tan(Math.PI / 4 + (lat * Math.PI) / 360)) / Math.PI) / 2;
export const lonOf = (x: number) => x * 360 - 180;
export const latOf = (y: number) => (360 / Math.PI) * Math.atan(Math.exp(Math.PI * (1 - 2 * y))) - 90;

/** The world's width in pixels at a zoom. */
export const worldSize = (zoom: number) => TILE_SIZE * 2 ** zoom;
