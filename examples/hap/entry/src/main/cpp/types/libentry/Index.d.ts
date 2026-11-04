export interface AbilityStats {
  detail: string;
  surfaceX: number;
  surfaceY: number;
  events: number;
  frames: number;
  wakes: number;
  surfaceGeneration: number;
  example: string;
  error: string;
}
export const readStats: () => AbilityStats;
export const selectExample: (name: string) => void;

export const setExitHandler: (handler: () => void) => void;

export const setSurfaceOrigin: (x: number, y: number) => void;
