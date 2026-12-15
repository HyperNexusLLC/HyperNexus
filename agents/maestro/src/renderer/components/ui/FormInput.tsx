/**
 * ui/FormInput — text input with ref-forwarding and submit-on-Enter.
 * Reconstructed from FileExplorerPanel call site (ref, theme, value,
 * onChange, onSubmit props).
 */
import React, { useCallback, forwardRef } from 'react';

export interface FormInputProps {
  theme: { colors: Record<string, string> };
  value: string;
  onChange: (value: string) => void;
  onSubmit: () => void;
  placeholder?: string;
  className?: string;
  style?: React.CSSProperties;
}

export const FormInput = forwardRef<HTMLInputElement, FormInputProps>(
  function FormInput({ theme, value, onChange, onSubmit, placeholder, className, style }, ref) {
    const handleKeyDown = useCallback(
      (e: React.KeyboardEvent) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          onSubmit();
        }
        e.stopPropagation();
      },
      [onSubmit]
    );

    return (
      <input
        ref={ref}
        type="text"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder={placeholder}
        className={className}
        style={{
          width: '100%',
          padding: '4px 8px',
          border: `1px solid ${theme.colors.border ?? '#404040'}`,
          borderRadius: 4,
          background: theme.colors.bgInput ?? '#404040',
          color: theme.colors.textMain ?? '#d4d4d4',
          fontSize: 13,
          outline: 'none',
          ...style,
        }}
      />
    );
  }
);
