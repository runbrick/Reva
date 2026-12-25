// Rebuild with npm ci --ignore-scripts && node build.cjs. Node isn't needed at runtime.
const fs = require('node:fs');
const esbuild = require('esbuild');
const deps = require('./package.json').dependencies;
const groups = {
  node: ['path-browserify','assert','buffer','util','url','punycode','querystring-es3',
         'string_decoder','stream-browserify','events'],
};
const aliases = {'path-browserify':'path', 'querystring-es3':'querystring','stream-browserify':'stream'};
const inputs = new Set();
fs.mkdirSync('dist', {recursive:true});
for (const name of [...Object.keys(deps).filter(n => !['esbuild',...groups.node].includes(n)), 'node']) {
  const src = name === 'node'
    ? groups.node.map(n =>
      'exports['+JSON.stringify(aliases[n] || n)+'] = require("'+n+'");').join('\n')
    : 'module.exports = require("'+name+'");';
  const result = esbuild.buildSync({
    stdin: {contents:src, resolveDir:__dirname}, bundle:true, platform:'browser',
    format:'cjs', minify:true, legalComments:'inline', target:'es2020', supported:{'async-generator':false,'dynamic-import':false},
    define:{global:'globalThis'}, metafile:true,
    outfile:'dist/'+name+'.js',
  });
  // Goja has Unicode mode but no Unicode sets. The pinned JSONPath patterns
  // use no set operations, so the older Unicode flag suffices.
  if (name === 'jsonpath-plus') {
    const path = 'dist/'+name+'.js';
    fs.writeFileSync(path, fs.readFileSync(path,'utf8').replace(/,"(g?)v"\)/g, ',"$1u")'));
  }
  for (const file of Object.keys(result.metafile.inputs)) {
    if (file.startsWith("(disabled)")) continue;
    const match = file.match(/^(.*node_modules\/(?:@[^/]+\/)?[^/]+)/);
    if (match) inputs.add(match[1]);
  }
}
const notices = [];
for (const dir of [...inputs].sort()) {
  const info = JSON.parse(fs.readFileSync(dir+'/package.json'));
  const file = fs.readdirSync(dir).find(n => /^(licen[cs]e|copying)(\.|$)/i.test(n));
  let notice;
  if (file) notice = fs.readFileSync(dir+'/'+file,'utf8').trim();
  else if (info.name === 'assertion-error')
    notice = fs.readFileSync(dir+'/README.md','utf8').split('## License')[1].trim();
  else if (['punycode','sm-crypto-v2'].includes(info.name)) {
    const author = info.name === 'punycode' ? 'Mathias Bynens' : 'june_01';
    const mit = fs.readFileSync('node_modules/assertion-error/README.md','utf8').split('Permission is hereby granted')[1];
    notice = 'Copyright (c) '+author+'\n\nPermission is hereby granted'+mit.trimEnd();
  } else throw Error('Missing license: '+dir);
  notices.push(info.name+' '+info.version+' ('+(info.license || info.licenses[0].type)+')\n'+
    notice);
}
fs.writeFileSync('NOTICES.txt', notices.join('\n\n').replace(/[ \t]+$/gm,'')+'\n');
