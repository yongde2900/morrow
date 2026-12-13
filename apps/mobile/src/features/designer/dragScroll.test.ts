import { autoScrollSpeed, cardStep, maxScrollSpeed, targetIndex } from './dragScroll';

describe('autoScrollSpeed', () => {
  // 可視範圍是畫面上的 100 到 900。
  const speed = (fingerY: number) => autoScrollSpeed(fingerY, 100, 800);

  it('does not scroll away from the edges', () => {
    expect(speed(500)).toBe(0);
    expect(speed(180)).toBe(0);
    expect(speed(820)).toBe(0);
  });

  it('scrolls up near the top and down near the bottom', () => {
    expect(speed(140)).toBeLessThan(0);
    expect(speed(860)).toBeGreaterThan(0);
  });

  it('goes faster closer to the edge, up to a limit', () => {
    expect(speed(880)).toBeGreaterThan(speed(840));
    expect(speed(120)).toBeLessThan(speed(160));
    expect(speed(900)).toBe(maxScrollSpeed);
    expect(speed(1000)).toBe(maxScrollSpeed);
    expect(speed(0)).toBe(-maxScrollSpeed);
  });
});

describe('targetIndex', () => {
  it('follows the finger', () => {
    expect(targetIndex(0, 0, 0, 10)).toBe(0);
    expect(targetIndex(0, 2 * cardStep, 0, 10)).toBe(2);
    expect(targetIndex(5, -2 * cardStep, 0, 10)).toBe(3);
  });

  it('adds what the list scrolled while dragging', () => {
    expect(targetIndex(0, cardStep, 3 * cardStep, 10)).toBe(4);
    expect(targetIndex(8, -cardStep, -3 * cardStep, 10)).toBe(4);
  });

  it('stays inside the list', () => {
    expect(targetIndex(1, -5 * cardStep, -5 * cardStep, 10)).toBe(0);
    expect(targetIndex(1, 20 * cardStep, 20 * cardStep, 10)).toBe(9);
  });
});
