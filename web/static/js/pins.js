// Pins mark problem elements. A pinned element is compared only against
// shifts of the same cause class, and pins survive reload via storage.
export function createPin({ selector, containerId, cause, label, now = Date.now() }) {
  if (!selector) throw new Error('pin requires a selector');
  return {
    id: `pin-${now.toString(36)}-${Math.random().toString(36).slice(2, 8)}`,
    selector,
    containerId: containerId || '',
    cause: cause || '',
    label: label || selector,
    pinnedAt: now,
  };
}

export function addPin(storage, pinInput) {
  const pins = storage.getPins();
  const duplicate = pins.some(
    (pin) => pin.selector === pinInput.selector && pin.cause === (pinInput.cause || ''),
  );
  if (duplicate) return { added: false, reason: 'duplicate', pins };
  const pin = createPin(pinInput);
  pins.push(pin);
  storage.savePins(pins);
  return { added: true, pin, pins };
}

export function removePin(storage, pinId) {
  const pins = storage.getPins().filter((pin) => pin.id !== pinId);
  storage.savePins(pins);
  return pins;
}

// matchingPins returns pins that apply to a record. When a pin carries a
// cause, the record must share it (same-class scenario only).
export function matchingPins(pins, record) {
  return pins.filter((pin) => {
    if (pin.selector !== record.selector) return false;
    if (pin.cause && pin.cause !== record.cause) return false;
    return true;
  });
}

export function isPinned(pins, record) {
  return matchingPins(pins, record).length > 0;
}

// restorePins re-binds stored pins to current DOM elements. Missing elements
// are reported rather than silently dropped so recovery stays transparent.
export function restorePins(storage, doc = typeof document !== 'undefined' ? document : null) {
  const pins = storage.getPins();
  if (!doc) return { restored: [], missing: pins.map((pin) => pin.selector) };

  const restored = [];
  const missing = [];
  for (const pin of pins) {
    let element = null;
    try {
      element = doc.querySelector(pin.selector);
    } catch {
      element = null;
    }
    if (element) restored.push({ pin, element });
    else missing.push(pin.selector);
  }
  return { restored, missing };
}
