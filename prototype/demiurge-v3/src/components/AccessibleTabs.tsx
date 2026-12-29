/**
 * @fileoverview Accessible section switcher powered by Ant Design 6 `<Segmented>`.
 * Avoids `rc-tabs`'s hidden `.ant-tabs-nav-more` `<button>` inside `role="tablist"`,
 * guaranteeing strict WAI-ARIA 1.2 `aria-required-children` compliance across all views.
 */

import React, { useState } from 'react';
import { Segmented } from 'antd';

export interface AccessibleTabItem {
  key: string;
  label: string;
  children: React.ReactNode;
}

export const AccessibleTabs: React.FC<{
  items: AccessibleTabItem[];
  activeKey?: string;
  onChange?: (key: string) => void;
  size?: 'small' | 'middle';
}> = ({ items, activeKey, onChange, size = 'small' }) => {
  const [internalKey, setInternalKey] = useState<string>(items[0]?.key ?? '');
  const currentKey = activeKey ?? internalKey;
  const activeItem = items.find((it) => it.key === currentKey) ?? items[0];

  return (
    <div className="demi-acctabs">
      <div className="demi-acctabs-bar">
        <Segmented
          size={size}
          value={activeItem?.key}
          onChange={(val) => {
            const k = String(val);
            setInternalKey(k);
            onChange?.(k);
          }}
          options={items.map((it) => ({ label: it.label, value: it.key }))}
        />
      </div>
      <div className="demi-acctabs-pane">{activeItem?.children}</div>
    </div>
  );
};
