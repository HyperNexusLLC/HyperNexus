/**
 * LayerStackContext — modal/layer stacking manager.
 *
 * Reconstructed from call sites (registerLayer / unregisterLayer /
 * updateLayerHandler usage across 10+ renderer components) and the
 * ConfirmModal test spec which wraps renders in <LayerStackProvider>.
 */
import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef } from 'react';

export interface LayerConfig {
  type: 'modal' | 'popover' | 'lightbox';
  priority: number;
  blocksLowerLayers: boolean;
  capturesFocus: boolean;
  focusTrap: 'strict' | 'lenient' | 'none';
  onClose?: () => void;
  onKeyDown?: (e: React.KeyboardEvent) => void;
}

interface LayerEntry extends LayerConfig {
  id: string;
}

interface LayerStackContextValue {
  registerLayer: (config: LayerConfig) => string;
  unregisterLayer: (id: string) => void;
  updateLayerHandler: (id: string, handler: () => void) => void;
  getTopLayer: () => LayerEntry | null;
  layers: LayerEntry[];
}

const LayerStackContext = createContext<LayerStackContextValue | null>(null);

let layerCounter = 0;

export function LayerStackProvider({ children }: { children: React.ReactNode }) {
  const layersRef = useRef<LayerEntry[]>([]);

  const registerLayer = useCallback((config: LayerConfig): string => {
    const id = `layer-${++layerCounter}`;
    const entry: LayerEntry = { ...config, id };
    layersRef.current = [...layersRef.current, entry];
    return id;
  }, []);

  const unregisterLayer = useCallback((id: string) => {
    layersRef.current = layersRef.current.filter((l) => l.id !== id);
  }, []);

  const updateLayerHandler = useCallback((id: string, handler: () => void) => {
    layersRef.current = layersRef.current.map((l) =>
      l.id === id ? { ...l, onClose: handler } : l
    );
  }, []);

  const getTopLayer = useCallback((): LayerEntry | null => {
    if (layersRef.current.length === 0) return null;
    return layersRef.current.reduce((top, l) => (l.priority > top.priority ? l : top));
  }, []);

  // Global Escape key handler: dispatch to the top layer's onClose
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        const top = getTopLayer();
        if (top?.onClose) {
          e.stopPropagation();
          top.onClose();
        }
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [getTopLayer]);

  const value = useMemo(
    () => ({
      registerLayer,
      unregisterLayer,
      updateLayerHandler,
      getTopLayer,
      layers: layersRef.current,
    }),
    [registerLayer, unregisterLayer, updateLayerHandler, getTopLayer]
  );

  return <LayerStackContext.Provider value={value}>{children}</LayerStackContext.Provider>;
}

export function useLayerStack(): LayerStackContextValue {
  const ctx = useContext(LayerStackContext);
  if (!ctx) {
    throw new Error('useLayerStack must be used within a LayerStackProvider');
  }
  return ctx;
}
