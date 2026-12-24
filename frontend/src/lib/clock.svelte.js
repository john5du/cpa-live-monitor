export const clock = $state({now: 0});

export function setClockNow(value) {
  clock.now = value;
}
