const { withNx } = require('@nx/next/plugins/with-nx')

/**
 * @type {import('@nx/next/plugins/with-nx').WithNxOptions}
 **/
const nextConfig = {
  // Files such as page.dev.tsx only exist in development. The content editor uses this.
  pageExtensions: [
    ...(process.env.NODE_ENV === 'development' ? ['dev.tsx', 'dev.ts'] : []),
    'tsx',
    'ts',
    'jsx',
    'js',
  ],
  nx: {
    // Set this to true if you would like to use SVGR
    // See: https://github.com/gregberge/svgr
    svgr: false,
  },
}

module.exports = withNx(nextConfig)
