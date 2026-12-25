import { useState } from 'react';

import { TextField } from '@/units/text-field';

import { ListRow } from './index';

/** A new thing's name, typed where its row will be: Enter adds it, Escape or
 *  an empty name puts the row away (home-d21). */
export function NewRow({
  label,
  placeholder,
  onAdd,
  onClose,
}: {
  label: string;
  placeholder: string;
  onAdd: (name: string) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState('');
  return (
    <ListRow
      title=""
      wrap
      titleField={
        <TextField
          label={label}
          placeholder={placeholder}
          value={name}
          onChange={setName}
          onCommit={(v) => {
            const typed = v.trim();
            onClose();
            if (typed !== '') onAdd(typed);
          }}
          onCancel={onClose}
          inline="row"
          autoFocus
        />
      }
      meta={['Enter adds it']}
    />
  );
}
