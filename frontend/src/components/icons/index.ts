import { defineComponent, h, type Component, type PropType } from 'vue'
import {
  PhAlarm,
  PhArchive,
  PhArrowBendUpLeft,
  PhArrowCounterClockwise,
  PhArrowDown,
  PhArrowElbowDownRight,
  PhArrowElbowLeftUp,
  PhArrowLeft,
  PhArrowRight,
  PhArrowSquareOut,
  PhArrowUUpLeft,
  PhArrowUp,
  PhArrowsClockwise,
  PhArrowsDownUp,
  PhArrowsOutSimple,
  PhAt,
  PhBell,
  PhBookOpen,
  PhBookmarkSimple,
  PhBriefcase,
  PhBug,
  PhBuildings,
  PhCalendar,
  PhCalendarDots,
  PhCar,
  PhCaretDoubleLeft,
  PhCaretDoubleRight,
  PhCaretDown,
  PhCaretLeft,
  PhCaretRight,
  PhCaretUp,
  PhChartBar,
  PhChatCircle,
  PhCheck,
  PhCheckCircle,
  PhCheckSquare,
  PhCircle,
  PhCircleDashed,
  PhCircleNotch,
  PhClipboardText,
  PhClock,
  PhCloudCheck,
  PhCode,
  PhColumns,
  PhCommand,
  PhCopy,
  PhCurrencyCircleDollar,
  PhDeviceMobile,
  PhDotsThree,
  PhDotsThreeVertical,
  PhDownloadSimple,
  PhEye,
  PhEyeSlash,
  PhFileText,
  PhFiles,
  PhFlag,
  PhFloppyDisk,
  PhFlowArrow,
  PhFolder,
  PhFolderOpen,
  PhFolderSimplePlus,
  PhFunnel,
  PhFunnelSimple,
  PhGear,
  PhGitMerge,
  PhGitPullRequest,
  PhGridFour,
  PhHammer,
  PhHash,
  PhHeart,
  PhHouse,
  PhInfo,
  PhKanban,
  PhKey,
  PhLeaf,
  PhLightbulb,
  PhLightning,
  PhLink,
  PhLinkBreak,
  PhLinkSimple,
  PhList,
  PhListBullets,
  PhListChecks,
  PhListPlus,
  PhLock,
  PhLockOpen,
  PhMagnifyingGlass,
  PhMinusCircle,
  PhMoon,
  PhPackage,
  PhPalette,
  PhPaperclip,
  PhPause,
  PhPencilSimple,
  PhPlay,
  PhPlugs,
  PhPlus,
  PhPlusCircle,
  PhPushPin,
  PhPushPinSlash,
  PhQuestion,
  PhRadioButton,
  PhRepeat,
  PhRocketLaunch,
  PhRows,
  PhShapes,
  PhShareNetwork,
  PhShieldCheck,
  PhShieldSlash,
  PhShoppingCart,
  PhSidebarSimple,
  PhSignOut,
  PhSlidersHorizontal,
  PhSmiley,
  PhSparkle,
  PhSquare,
  PhSquaresFour,
  PhStack,
  PhStar,
  PhSun,
  PhTable,
  PhTag,
  PhTarget,
  PhTextT,
  PhTrash,
  PhTray,
  PhTrayArrowUp,
  PhTreeStructure,
  PhUploadSimple,
  PhUser,
  PhUserCheck,
  PhUserPlus,
  PhUsers,
  PhUsersThree,
  PhWallet,
  PhWarning,
  PhWarningCircle,
  PhWrench,
  PhX,
  PhXCircle,
} from '@phosphor-icons/vue'

type IconWeight = 'thin' | 'light' | 'regular' | 'bold' | 'fill' | 'duotone'

/**
 * The icons of the interface: Phosphor (MIT), light weight at rest. Pass `weight="fill"` for an active
 * state (pinned, favorite, selected). The names stay the ones the code already used, so that one file
 * decides which drawing each place shows.
 */
function icon(drawing: Component, mirrored = false) {
  return defineComponent({
    inheritAttrs: false,
    props: {
      weight: { type: String as PropType<IconWeight>, default: 'light' },
      size: { type: [String, Number], default: 24 },
    },
    setup(props, { attrs }) {
      return () =>
        h(drawing, {
          ...attrs,
          weight: props.weight,
          size: props.size,
          mirrored,
          'data-weight': props.weight,
        })
    },
  })
}

export const AlertCircle = icon(PhWarningCircle)
export const AlertTriangle = icon(PhWarning)
export const Archive = icon(PhArchive)
export const ArchiveRestore = icon(PhTrayArrowUp)
export const ArrowDown = icon(PhArrowDown)
export const ArrowLeft = icon(PhArrowLeft)
export const ArrowRight = icon(PhArrowRight)
export const ArrowUp = icon(PhArrowUp)
export const ArrowUpDown = icon(PhArrowsDownUp)
export const AtSign = icon(PhAt)
export const BarChart3 = icon(PhChartBar)
export const Bell = icon(PhBell)
export const BookOpen = icon(PhBookOpen)
export const Bookmark = icon(PhBookmarkSimple)
export const Boxes = icon(PhPackage)
export const Briefcase = icon(PhBriefcase)
export const Bug = icon(PhBug)
export const Building2 = icon(PhBuildings)
export const Calendar = icon(PhCalendar)
export const CalendarClock = icon(PhAlarm)
export const CalendarDays = icon(PhCalendarDots)
export const Car = icon(PhCar)
export const Check = icon(PhCheck)
export const CheckSquare = icon(PhCheckSquare)
export const ChevronDown = icon(PhCaretDown)
export const ChevronLeft = icon(PhCaretLeft)
export const ChevronRight = icon(PhCaretRight)
export const ChevronUp = icon(PhCaretUp)
export const ChevronsLeft = icon(PhCaretDoubleLeft)
export const ChevronsRight = icon(PhCaretDoubleRight)
export const Circle = icon(PhCircle)
export const CircleCheck = icon(PhCheckCircle)
export const CircleCheckIcon = icon(PhCheckCircle)
export const CircleDashed = icon(PhCircleDashed)
export const CircleDollarSign = icon(PhCurrencyCircleDollar)
export const CircleDot = icon(PhRadioButton)
export const CircleMinus = icon(PhMinusCircle)
export const CirclePlus = icon(PhPlusCircle)
export const CircleX = icon(PhXCircle)
export const ClipboardList = icon(PhClipboardText)
export const Clock = icon(PhClock)
export const Clock3 = icon(PhClock)
export const CloudCheck = icon(PhCloudCheck)
export const Code = icon(PhCode)
export const Columns3 = icon(PhColumns)
export const Command = icon(PhCommand)
export const Copy = icon(PhCopy)
export const CornerDownRight = icon(PhArrowElbowDownRight)
export const CornerLeftUp = icon(PhArrowElbowLeftUp)
export const Download = icon(PhDownloadSimple)
export const Ellipsis = icon(PhDotsThree)
export const EllipsisVertical = icon(PhDotsThreeVertical)
export const ExternalLink = icon(PhArrowSquareOut)
export const Eye = icon(PhEye)
export const EyeOff = icon(PhEyeSlash)
export const FileStack = icon(PhFiles)
export const FileText = icon(PhFileText)
export const Filter = icon(PhFunnel)
export const Flag = icon(PhFlag)
export const Folder = icon(PhFolder)
export const FolderInput = icon(PhFolderOpen)
export const FolderPlus = icon(PhFolderSimplePlus)
export const GitMerge = icon(PhGitMerge)
export const GitPullRequest = icon(PhGitPullRequest)
export const Hammer = icon(PhHammer)
export const Hash = icon(PhHash)
export const Heart = icon(PhHeart)
export const HelpCircle = icon(PhQuestion)
export const Home = icon(PhHouse)
export const Inbox = icon(PhTray)
export const Info = icon(PhInfo)
export const InfoIcon = icon(PhInfo)
export const Kanban = icon(PhKanban)
export const KeyRound = icon(PhKey)
export const Layers = icon(PhStack)
export const Layers3 = icon(PhStack)
export const LayoutDashboard = icon(PhSquaresFour)
export const LayoutGrid = icon(PhGridFour)
export const Leaf = icon(PhLeaf)
export const Lightbulb = icon(PhLightbulb)
export const Link = icon(PhLink)
export const Link2 = icon(PhLinkSimple)
export const List = icon(PhListBullets)
export const ListChecks = icon(PhListChecks)
export const ListFilter = icon(PhFunnelSimple)
export const ListPlus = icon(PhListPlus)
export const ListTodo = icon(PhListChecks)
export const ListTree = icon(PhTreeStructure)
export const Loader2Icon = icon(PhCircleNotch)
export const LoaderCircle = icon(PhCircleNotch)
export const Lock = icon(PhLock)
export const LockOpen = icon(PhLockOpen)
export const LogOut = icon(PhSignOut)
export const Maximize2 = icon(PhArrowsOutSimple)
export const Menu = icon(PhList)
export const MessageSquare = icon(PhChatCircle)
export const Moon = icon(PhMoon)
export const OctagonXIcon = icon(PhXCircle)
export const Palette = icon(PhPalette)
export const PanelLeft = icon(PhSidebarSimple)
export const PanelRight = icon(PhSidebarSimple, true)
export const Paperclip = icon(PhPaperclip)
export const Pause = icon(PhPause)
export const Pencil = icon(PhPencilSimple)
export const Pin = icon(PhPushPin)
export const PinOff = icon(PhPushPinSlash)
export const Play = icon(PhPlay)
export const Plug = icon(PhPlugs)
export const Plus = icon(PhPlus)
export const RefreshCw = icon(PhArrowsClockwise)
export const Repeat = icon(PhRepeat)
export const Reply = icon(PhArrowBendUpLeft)
export const Rocket = icon(PhRocketLaunch)
export const RotateCcw = icon(PhArrowCounterClockwise)
export const Rows3 = icon(PhRows)
export const Save = icon(PhFloppyDisk)
export const Search = icon(PhMagnifyingGlass)
export const Settings = icon(PhGear)
export const Settings2 = icon(PhSlidersHorizontal)
export const Shapes = icon(PhShapes)
export const Share2 = icon(PhShareNetwork)
export const ShieldCheck = icon(PhShieldCheck)
export const ShieldOff = icon(PhShieldSlash)
export const ShoppingCart = icon(PhShoppingCart)
export const SlidersHorizontal = icon(PhSlidersHorizontal)
export const Smartphone = icon(PhDeviceMobile)
export const Smile = icon(PhSmiley)
export const Sparkles = icon(PhSparkle)
export const Square = icon(PhSquare)
export const Star = icon(PhStar)
export const Sun = icon(PhSun)
export const Table = icon(PhTable)
export const Tag = icon(PhTag)
export const Target = icon(PhTarget)
export const Text = icon(PhTextT)
export const Trash2 = icon(PhTrash)
export const TriangleAlert = icon(PhWarning)
export const TriangleAlertIcon = icon(PhWarning)
export const Undo2 = icon(PhArrowUUpLeft)
export const Unlink = icon(PhLinkBreak)
export const Upload = icon(PhUploadSimple)
export const UserPlus = icon(PhUserPlus)
export const UserRound = icon(PhUser)
export const UserRoundCheck = icon(PhUserCheck)
export const Users = icon(PhUsers)
export const UsersRound = icon(PhUsersThree)
export const Wallet = icon(PhWallet)
export const Workflow = icon(PhFlowArrow)
export const Wrench = icon(PhWrench)
export const X = icon(PhX)
export const XIcon = icon(PhX)
export const Zap = icon(PhLightning)
