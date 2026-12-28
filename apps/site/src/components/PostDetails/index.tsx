import type { PostSummary } from '../../lib/blog/types'

const formatDate = (date: string) =>
  new Intl.DateTimeFormat('en-US', { dateStyle: 'long', timeZone: 'UTC' }).format(new Date(date))

/** The kind of post, its date and how long it takes to read. */
const PostDetails = ({ post }: { post: PostSummary }) => (
  <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
    {post.isDraft && <span className="font-medium text-foreground">Draft</span>}
    <span className="font-medium text-foreground">{post.category}</span>
    <time dateTime={post.publishedAt}>{formatDate(post.publishedAt)}</time>
    <span>{post.readingMinutes} min read</span>
  </p>
)

export default PostDetails
