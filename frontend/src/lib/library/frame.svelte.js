// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// The frame around every page: the sidebar stands beside the page, or, in a narrow window, opens
// over it from a bar at the top.
import { innerWidth } from 'svelte/reactivity/window';
import { page } from '$app/state';

/** Narrower than this, the sidebar (248 px) would leave a page less than 900 px, where the pages turn
 * to their narrow layout: so those layouts only ever come together with the bar at the top. */
const NARROW = 1148;
/** The editor has its own column beside the text and needs more room for the text between the two. */
const NARROW_EDITOR = 1360;

class Frame {
	/** the sidebar opens over the page */
	drawer = $derived((innerWidth.current ?? 1440) < (page.route.id === '/editor' ? NARROW_EDITOR : NARROW));
	/** and is open right now */
	open = $state(false);
}

export const frame = new Frame();
