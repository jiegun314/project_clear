/** Width of one week column; the grid, the history view and the tests share it. */
export const WEEK_WIDTH = 96;

/**
 * Widths of the frozen index columns (15 columns A..O for MPS/Global/Local).
 * They add up to a fixed block so the header table and the body table agree on
 * the column grid.
 */
export const INDEX_WIDTHS = [110, 130, 150, 150, 170, 90, 100, 180, 150, 130, 130, 90, 80, 90, 90];

/**
 * Widths of the 18 index columns (A..R) on the Month End sheet: A..I, then
 * Base Code, SAP Code, Category, followed by US CATALOG..LOC.
 */
export const MONTH_END_INDEX_WIDTHS = [
  110, 130, 150, 150, 170, 90, 100, 180, 150,
  120, 120, 130,
  130, 130, 90, 80, 90, 125,
];

export const INDEX_BLOCK_WIDTH = INDEX_WIDTHS.reduce((a, b) => a + b, 0);
export const MONTH_END_INDEX_BLOCK_WIDTH = MONTH_END_INDEX_WIDTHS.reduce((a, b) => a + b, 0);

export function indexColumnWidth(indexCount: number, colIndex: number): number {
  const list = indexCount === 18 ? MONTH_END_INDEX_WIDTHS : INDEX_WIDTHS;
  return list[colIndex] ?? 120;
}

/**
 * Horizontal scroll width for the integration grid. `undefined` disables
 * horizontal scrolling: a grid without columns has nothing to scroll, and
 * pinning it to the index-block width painted a pointless scrollbar under the
 * empty placeholder.
 */
export function gridTableWidth(columnCount: number, weekCount: number): number | undefined {
  if (columnCount <= 0) return undefined;
  const indexCount = columnCount - weekCount;
  const blockWidth = indexCount === 18 ? MONTH_END_INDEX_BLOCK_WIDTH : INDEX_BLOCK_WIDTH;
  return blockWidth + weekCount * WEEK_WIDTH;
}
