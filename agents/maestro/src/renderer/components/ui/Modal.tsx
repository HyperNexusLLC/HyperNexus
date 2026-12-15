/**
 * Modal + ModalFooter — shared modal shell for the renderer layer.
 *
 * Reconstructed from call sites across 13+ components and the ConfirmModal
 * test spec (role=dialog, aria-modal, aria-label, tabIndex=-1, heading,
 * 3 buttons X/Cancel/Confirm, keydown stopPropagation, initialFocusRef).
 */
import React, { useCallback, useEffect, useRef } from 'react';
import { X } from 'lucide-react';
import { useLayerStack } from '../../contexts/LayerStackContext';

export interface ModalProps {
  theme: {
    colors: Record<string, string>;
    [key: string]: unknown;
  };
  title: string;
  priority: number;
  onClose: () => void;
  children: React.ReactNode;
  headerIcon?: React.ReactNode;
  width?: number;
  zIndex?: number;
  initialFocusRef?: React.RefObject<HTMLButtonElement | null>;
  footer?: React.ReactNode;
  customHeader?: React.ReactNode;
  showHeader?: boolean;
}

export function Modal({
  theme,
  title,
  priority,
  onClose,
  children,
  headerIcon,
  width = 450,
  zIndex,
  initialFocusRef,
  footer,
  customHeader,
  showHeader = true,
}: ModalProps) {
  const { registerLayer, unregisterLayer } = useLayerStack();
  const dialogRef = useRef<HTMLDivElement>(null);

  // Register with the layer stack for priority-based stacking
  useEffect(() => {
    const id = registerLayer({
      type: 'modal',
      priority,
      blocksLowerLayers: true,
      capturesFocus: true,
      focusTrap: 'lenient',
      onClose,
    });
    return () => unregisterLayer(id);
  }, [priority, onClose, registerLayer, unregisterLayer]);

  // Focus the designated element on mount
  useEffect(() => {
    if (initialFocusRef?.current) {
      initialFocusRef.current.focus();
    }
  }, [initialFocusRef]);

  // Stop keydown propagation so parent handlers don't fire
  const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
    e.stopPropagation();
  }, []);

  return (
    <div
      ref={dialogRef}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      tabIndex={-1}
      onKeyDown={handleKeyDown}
      style={{
        position: 'fixed',
        inset: 0,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        zIndex: zIndex ?? 10000,
        backgroundColor: 'rgba(0,0,0,0.5)',
      }}
    >
      <div
        style={{
          width,
          maxWidth: '90vw',
          maxHeight: '85vh',
          display: 'flex',
          flexDirection: 'column',
          backgroundColor: theme.colors.bgMain ?? '#1e1e1e',
          border: `1px solid ${theme.colors.border ?? '#404040'}`,
          borderRadius: 8,
          overflow: 'hidden',
        }}
      >
        {showHeader && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              padding: '12px 16px',
              borderBottom: `1px solid ${theme.colors.border ?? '#404040'}`,
            }}
          >
            {customHeader ?? (
              <>
                {headerIcon}
                <h2
                  style={{
                    flex: 1,
                    margin: 0,
                    fontSize: 14,
                    fontWeight: 600,
                    color: theme.colors.textMain ?? '#d4d4d4',
                  }}
                >
                  {title}
                </h2>
              </>
            )}
            <button
              onClick={onClose}
              aria-label="Close"
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                padding: 4,
                border: 'none',
                background: 'transparent',
                cursor: 'pointer',
                color: theme.colors.textDim ?? '#808080',
              }}
            >
              <X data-testid="x-icon" size={16} />
            </button>
          </div>
        )}

        <div style={{ flex: 1, overflow: 'auto', padding: 16 }}>
          {children}
        </div>

        {footer && (
          <div
            style={{
              borderTop: `1px solid ${theme.colors.border ?? '#404040'}`,
              padding: '12px 16px',
            }}
          >
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// ModalFooter
// ---------------------------------------------------------------------------

export interface ModalFooterProps {
  theme: {
    colors: Record<string, string>;
    [key: string]: unknown;
  };
  onCancel: () => void;
  onConfirm: () => void;
  destructive?: boolean;
  cancelLabel?: string;
  confirmLabel?: string;
  cancelButtonRef?: React.RefObject<HTMLButtonElement | null>;
  confirmButtonRef?: React.RefObject<HTMLButtonElement | null>;
}

export function ModalFooter({
  theme,
  onCancel,
  onConfirm,
  destructive = false,
  cancelLabel = 'Cancel',
  confirmLabel = 'Confirm',
  cancelButtonRef,
  confirmButtonRef,
}: ModalFooterProps) {
  return (
    <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
      <button
        ref={cancelButtonRef}
        onClick={onCancel}
        style={{
          padding: '6px 16px',
          border: `1px solid ${theme.colors.border ?? '#404040'}`,
          borderRadius: 4,
          background: 'transparent',
          color: theme.colors.textMain ?? '#d4d4d4',
          cursor: 'pointer',
          fontSize: 13,
        }}
      >
        {cancelLabel}
      </button>
      <button
        ref={confirmButtonRef}
        onClick={onConfirm}
        style={{
          padding: '6px 16px',
          border: 'none',
          borderRadius: 4,
          backgroundColor: destructive
            ? theme.colors.error ?? '#f14c4c'
            : theme.colors.accent ?? '#007acc',
          color: '#ffffff',
          cursor: 'pointer',
          fontSize: 13,
        }}
      >
        {confirmLabel}
      </button>
    </div>
  );
}
