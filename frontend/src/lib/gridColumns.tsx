import { Tooltip } from 'antd';
import { JNJ } from '../theme/jnj';
import type { ColumnsType } from 'antd/es/table';
import { indexColumnWidth, gridTableWidth } from './gridWidth';
import { formatIndexCell, isMonthEndRedRow } from './format';
import { indexSortKey } from './sortKeys';
import { buildWeekColumns } from '../components/weekColumns';
import type { GridHeader, GridRow } from '../types';
import type { SortState } from '../hooks/useTableQuery';

export interface GridColumnOptions {
  header: GridHeader | null;
  /** The main grid can collapse the two header rows; the archive window never does. */
  headerDisplay: 'twoRow' | 'oneRow';
  sort: SortState;
  /** The tooltip over an index column's title. */
  indexTitle: (columnNumber: number) => string;
  /**
   * The tooltip over a single index cell. The main grid uses it to name the
   * workbook and source row a value came from; the archive window shows nothing.
   */
  cellTitle?: (row: GridRow) => string | undefined;
}

/**
 * The columns both tables render: the fixed A..O index block followed by the
 * week columns, each declared sortable and showing the current direction.
 *
 * Index columns 9 (ITEM) and 15 (the second LOC) stay pinned to the left so they
 * remain visible when the table is scrolled sideways.
 */
export function buildGridColumns(opt: GridColumnOptions): {
  columns: ColumnsType<GridRow>;
  /** Undefined when there are no columns at all, which disables horizontal scrolling. */
  tableWidth: number | undefined;
} {
  const names: string[] = opt.header?.indexNames ?? [];
  const lastIndexCol = names.length > 0 ? names.length - 1 : 14;
  const indexCols: ColumnsType<GridRow> = names.map((name, i) => ({
    title: (
      <Tooltip title={opt.indexTitle(i + 1)}>
        <span>{name || `列${i + 1}`}</span>
      </Tooltip>
    ),
    dataIndex: ['index', i],
    key: indexSortKey(i),
    width: indexColumnWidth(names.length, i),
    fixed: i === 8 || i === lastIndexCol ? 'left' : undefined,
    ellipsis: true,
    render: (v: string, row) => {
      const label = opt.cellTitle?.(row);
      const isRedField = i === lastIndexCol && isMonthEndRedRow(row.index);
      const cell = (
        <span
          style={{
            color: isRedField ? JNJ.red : v === '' ? JNJ.textMuted : undefined,
            fontWeight: isRedField ? 600 : undefined,
          }}
        >
          {formatIndexCell(i, v, names.length)}
        </span>
      );
      return label ? <Tooltip title={label}>{cell}</Tooltip> : cell;
    },
  }));

  const all = [...indexCols, ...buildWeekColumns(opt.header?.weeks ?? [], opt.headerDisplay)];
  const columns = all.map((c) => {
    const key = String(c.key);
    return {
      ...c,
      sorter: true,
      sortOrder: opt.sort.field === key ? (opt.sort.desc ? ('descend' as const) : ('ascend' as const)) : null,
    };
  }) as ColumnsType<GridRow>;

  // An explicit pixel width keeps the header table and the body table on the same
  // grid; `max-content` let each of them solve the layout on its own.
  return { columns, tableWidth: gridTableWidth(columns.length, opt.header?.weeks?.length ?? 0) };
}
