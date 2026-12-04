// Lists will be the home page (PLAN-v3); until it is built, the address goes to Launchpads (HANDOFF, Launchpads moved).
import { redirect } from '@sveltejs/kit';

export const load = () => {
  redirect(307, '/launchpads');
};
