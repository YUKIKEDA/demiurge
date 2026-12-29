/**
 * @fileoverview Accessible wrapper around Ant Design 6 `<Select>` that binds an explicit `<label htmlFor={id}>`
 * to the internal `<input class="ant-select-input" role="combobox">` element (WCAG 4.1.2 compliance).
 */

import { useId } from 'react';
import { Select } from 'antd';
import type { SelectProps } from 'antd';

export interface LabeledSelectProps<ValueType = unknown> extends SelectProps<ValueType> {
  ariaLabel: string;
}

export function LabeledSelect<ValueType = unknown>({
  ariaLabel,
  id,
  ...rest
}: LabeledSelectProps<ValueType>) {
  const autoId = useId();
  const selectId = id ?? `sel-${autoId}`;
  return (
    <>
      <label htmlFor={selectId} className="demi-sr-only">
        {ariaLabel}
      </label>
      <Select<ValueType> id={selectId} popupMatchSelectWidth={false} virtual={false} {...rest} />
    </>
  );
}
