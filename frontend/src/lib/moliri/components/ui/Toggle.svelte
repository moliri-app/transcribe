<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ui/Toggle.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
  import Dropdown from '$lib/moliri/components/ui/Dropdown.svelte';

  /**
   * A setting that is on or off: a row with title, description and the switch.
   *
   * The switch is the only control in the row (`role="switch"`, named by the title, described by
   * the description and the info text); the row around it is its label, so a click anywhere on it
   * toggles. The info icon is a button of its own beside the title, not inside the switch.
   * Extra attributes (`data-testid`, `aria-label`) go onto the switch.
   */
  let {
    checked = $bindable(),
    disabled = false,
    title = '',
    description = '',
    tooltip = null,
    icon = null,
    onclick = undefined,
    ...restProps
  } = $props();

  const id = $props.id();
  const switchId = `${id}-switch`;
  const titleId = `${id}-title`;
  const descId = `${id}-desc`;
  const tipId = `${id}-tip`;

  let infoOpen = $state(false);

  const describedBy = $derived(
    [description ? descId : '', tooltip ? tipId : ''].filter(Boolean).join(' ') || undefined
  );

  function handleClick(/** @type {MouseEvent} */ event) {
    if (disabled) {
      event.preventDefault();
      return;
    }
    checked = !checked;
    onclick?.(event);
  }
</script>

<div class="toggle-item" class:disabled>
  <label class="toggle-content" for={switchId}>
    <span class="toggle-title-row">
      {#if icon}
        <span class="toggle-icon">
          {@render icon()}
        </span>
      {/if}
      <span class="toggle-title" id={titleId}>{title}</span>
      {#if tooltip}
        <Dropdown triggerMode="hover" plainTrigger bind:isOpen={infoOpen}>
          {#snippet trigger()}
            <!-- Keyboard: the explanation shows while the icon has the focus. A click on it must
                 not reach the label, which would toggle the switch. -->
            <button
              type="button"
              class="toggle-info"
              aria-label="Explanation"
              aria-describedby={tipId}
              onclick={(e) => e.preventDefault()}
              onfocus={() => (infoOpen = true)}
              onblur={() => (infoOpen = false)}
            >
              <IconMaterialSymbolsInfoOutlineRounded class="info-icon" />
            </button>
          {/snippet}
          {#snippet children()}
            <div class="tooltip-content">
              <strong>{@html tooltip.title}</strong>
              <p>{@html tooltip.content}</p>
            </div>
          {/snippet}
        </Dropdown>
        <span hidden id={tipId}>{@html tooltip.content}</span>
      {/if}
    </span>
    {#if description}
      <span class="toggle-desc" id={descId}>{description}</span>
    {/if}
  </label>
  <button
    type="button"
    id={switchId}
    role="switch"
    class="toggle-button"
    aria-checked={!!checked}
    aria-disabled={disabled || undefined}
    aria-labelledby={title ? titleId : undefined}
    aria-describedby={describedBy}
    onclick={handleClick}
    {...restProps}
  >
    <span class="toggle-switch" class:checked>
      <span class="toggle-slider"></span>
    </span>
  </button>
</div>

<style>
  .toggle-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.75rem;
    background-color: hsl(var(--color-switch-surface));
    border-radius: 0.5rem;
    width: 100%;
    box-sizing: border-box;
    cursor: pointer;
    transition: all 0.2s ease;
    text-align: left;
    margin-top: 0.25rem;
  }

  /* Hover war das Schiefergrau (bg-tertiary): darauf fiel die Beschreibung auf etwa 2:1.
     Jetzt bleibt die Fläche, ein Rand zeigt den Hover. */
  .toggle-item:hover {
    box-shadow: inset 0 0 0 1px hsl(var(--color-border-secondary));
  }

  .toggle-item.disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .toggle-item.disabled:hover {
    box-shadow: none;
  }

  .toggle-item.disabled .toggle-switch {
    opacity: 0.7;
  }

  /* The label fills the row, so a click anywhere left of the switch toggles it. */
  .toggle-content {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    flex: 1;
    min-width: 0;
    cursor: inherit;
  }

  .toggle-title {
    font-weight: 600;
    color: hsl(var(--color-neutral-100));
    font-size: 0.875rem;
    font-family: var(--font-ui);
  }

  .toggle-desc {
    font-size: 0.75rem;
    color: hsl(var(--color-switch-muted));
    font-family: var(--font-ui);
  }

  /* Title row with icon and info */
  .toggle-title-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .toggle-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    flex-shrink: 0;
    margin-right: 0.125rem;
  }

  .toggle-icon :global(.logo-icon) {
    width: auto;
    height: 16px;
  }

  .toggle-info {
    display: inline-flex;
    padding: 0;
    border: none;
    background: none;
    border-radius: 50%;
    color: hsl(var(--color-switch-muted));
    cursor: help;
  }

  .toggle-info :global(.info-icon) {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
  }

  .toggle-info:hover,
  .toggle-info:focus-visible {
    color: hsl(var(--color-neutral-100));
  }

  .toggle-button {
    display: flex;
    flex-shrink: 0;
    padding: 0;
    border: none;
    background: none;
    border-radius: 12px;
    cursor: inherit;
  }

  .toggle-button:focus-visible {
    outline: 2px solid hsl(var(--color-border-focus));
    outline-offset: 2px;
  }

  /* Track and knob hold 3:1 against each other and against the row (WCAG 1.4.11): off a dark
     grey track under a paper knob, on signal green under an ink knob (DESIGN.md: green carries
     ink). Before, the grey track had 2.5:1 to the knob and the green one 1.3:1. Pairs in
     src/lib/design/contrast.test.js. */
  .toggle-switch {
    position: relative;
    width: 44px;
    height: 24px;
    background-color: hsl(var(--color-switch-muted));
    border-radius: 12px;
    transition: background-color 0.2s ease;
  }

  .toggle-item:hover .toggle-switch {
    background-color: hsl(var(--color-neutral-100));
  }

  .toggle-item.disabled:hover .toggle-switch {
    background-color: hsl(var(--color-switch-muted));
  }

  .toggle-switch.checked {
    background-color: hsl(var(--color-switch-on)) !important;
  }

  .toggle-slider {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 20px;
    height: 20px;
    background-color: hsl(var(--color-switch-knob));
    border-radius: 50%;
    transition: transform 0.2s ease, background-color 0.2s ease;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
  }

  .toggle-switch.checked .toggle-slider {
    transform: translateX(20px);
    background-color: hsl(var(--color-switch-knob-on));
  }

  /* Tooltip content styling */
  :global(.tooltip-content) {
    padding: 0.75rem;
    background-color: hsl(0, 0%, 98%);
    border-radius: 0.5rem;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
    max-width: 280px;
    font-family: var(--font-ui);
  }

  :global(.tooltip-content strong) {
    display: block;
    font-weight: 600;
    color: hsl(210, 4%, 11%);
    margin-bottom: 0.5rem;
    font-size: 0.875rem;
  }

  :global(.tooltip-content p) {
    margin: 0;
    font-size: 0.8rem;
    color: hsl(210, 4%, 11%);
    line-height: 1.4;
    opacity: 0.8;
  }
</style>
