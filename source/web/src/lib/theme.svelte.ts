export const theme = $state<{ dark: boolean }>({ dark: false });

export function applyTheme(dark: boolean) {
	theme.dark = dark;
	document.documentElement.dataset.theme = dark ? 'dark' : 'light';
}

export function initTheme() {
	const s = localStorage.getItem('theme');
	applyTheme(s ? s === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches);
}

export function toggleTheme() {
	localStorage.setItem('theme', theme.dark ? 'light' : 'dark');
	applyTheme(!theme.dark);
}
