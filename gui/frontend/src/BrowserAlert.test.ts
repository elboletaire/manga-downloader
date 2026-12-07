import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { BrowserAlert } from './BrowserAlert';

const props = { message: 'Solve the check in the browser window', onShow: () => undefined, onDismiss: () => undefined };

describe('BrowserAlert', () => {
  it('shows its title and buttons in English by default', () => {
    const html = renderToStaticMarkup(createElement(BrowserAlert, props));
    expect(html).toContain('The browser needs you');
    expect(html).toContain('Dismiss');
    expect(html).toContain('Show the browser window');
    expect(html).toContain('Solve the check in the browser window');
    expect(html).toContain('role="alertdialog"');
  });
});
